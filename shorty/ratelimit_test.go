package shorty

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestLimiter() (*Limiter, *fakeClock) {
	c := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	l := NewLimiter(5, 1, 10*time.Minute)
	l.now = c.now
	return l, c
}

func postFrom(t *testing.T, h http.Handler, addr string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/links", strings.NewReader(`{"url":"https://example.com/x"}`))
	req.RemoteAddr = addr
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCreateRateLimited(t *testing.T) {
	l, clock := newTestLimiter()
	h := HandlerWithLimiter(NewStore(), l)
	for i := range 5 {
		if rec := postFrom(t, h, "10.0.0.1:1234"); rec.Code != http.StatusCreated {
			t.Fatalf("create %d: got %d, want 201", i+1, rec.Code)
		}
	}
	rec := postFrom(t, h, "10.0.0.1:5555") // same host, other port
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("6th create: got %d, want 429", rec.Code)
	}
	ra, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil || ra < 1 {
		t.Fatalf("Retry-After = %q, want whole seconds >= 1", rec.Header().Get("Retry-After"))
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q", ct)
	}
	var body struct{ Error string }
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || body.Error == "" {
		t.Fatalf("want JSON error body, got err=%v body=%+v", err, body)
	}

	clock.advance(time.Second)
	if rec := postFrom(t, h, "10.0.0.1:1234"); rec.Code != http.StatusCreated {
		t.Fatalf("after 1s: got %d, want 201", rec.Code)
	}
	if rec := postFrom(t, h, "10.0.0.1:1234"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second after 1s: got %d, want 429", rec.Code)
	}
}

func TestRetryAfterRoundsUp(t *testing.T) {
	l, clock := newTestLimiter()
	for range 5 {
		l.Allow("a")
	}
	clock.advance(300 * time.Millisecond)
	ok, wait := l.Allow("a")
	if ok || wait != 700*time.Millisecond {
		t.Fatalf("got ok=%v wait=%v, want false 700ms", ok, wait)
	}
	if got := retryAfterSeconds(wait); got != 1 {
		t.Fatalf("retryAfterSeconds(700ms) = %d, want 1", got)
	}
	if got := retryAfterSeconds(1500 * time.Millisecond); got != 2 {
		t.Fatalf("retryAfterSeconds(1.5s) = %d, want 2", got)
	}
	if got := retryAfterSeconds(0); got != 1 {
		t.Fatalf("retryAfterSeconds(0) = %d, want 1", got)
	}
}

func TestClientsHaveSeparateBuckets(t *testing.T) {
	l, _ := newTestLimiter()
	h := HandlerWithLimiter(NewStore(), l)
	for range 5 {
		postFrom(t, h, "10.0.0.1:1")
	}
	if rec := postFrom(t, h, "10.0.0.1:1"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("client A: got %d, want 429", rec.Code)
	}
	for i := range 5 {
		if rec := postFrom(t, h, "[2001:db8::2]:1"); rec.Code != http.StatusCreated {
			t.Fatalf("client B create %d: got %d, want 201", i+1, rec.Code)
		}
	}
}

func TestIgnoresXForwardedFor(t *testing.T) {
	l, _ := newTestLimiter()
	h := HandlerWithLimiter(NewStore(), l)
	for i := range 6 {
		req := httptest.NewRequest(http.MethodPost, "/links", strings.NewReader(`{"url":"https://example.com/x"}`))
		req.RemoteAddr = "10.0.0.1:1"
		req.Header.Set("X-Forwarded-For", "192.0.2."+strconv.Itoa(i))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if i == 5 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("6th create with spoofed XFF: got %d, want 429", rec.Code)
		}
	}
}

func TestRedirectNotLimited(t *testing.T) {
	l, _ := newTestLimiter()
	s := NewStore()
	code, err := s.Save("https://example.com/r")
	if err != nil {
		t.Fatal(err)
	}
	h := HandlerWithLimiter(s, l)
	for range 5 {
		postFrom(t, h, "10.0.0.1:1")
	}
	for i := range 20 {
		req := httptest.NewRequest(http.MethodGet, "/r/"+code, nil)
		req.RemoteAddr = "10.0.0.1:1"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusFound {
			t.Fatalf("redirect %d: got %d, want 302", i+1, rec.Code)
		}
	}
}

func TestIdleBucketsRemoved(t *testing.T) {
	l, clock := newTestLimiter()
	l.Allow("a")
	l.Allow("b")
	if n := l.Len(); n != 2 {
		t.Fatalf("Len = %d, want 2", n)
	}
	clock.advance(5 * time.Minute)
	l.Allow("b") // b stays active
	clock.advance(5*time.Minute + time.Second)
	l.Allow("c")
	if n := l.Len(); n != 2 {
		t.Fatalf("Len after idle = %d, want 2 (b, c)", n)
	}
	l.mu.Lock()
	_, hasA := l.buckets["a"]
	l.mu.Unlock()
	if hasA {
		t.Fatal("idle bucket a was not removed")
	}
}

func TestLimiterConcurrent(t *testing.T) {
	l := NewLimiter(5, 1, 10*time.Minute)
	done := make(chan bool)
	for i := range 8 {
		go func() {
			for range 100 {
				l.Allow(strconv.Itoa(i % 3))
			}
			done <- true
		}()
	}
	for range 8 {
		<-done
	}
}
