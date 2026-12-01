package shorty

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Default limits for POST /links.
const (
	DefaultBurst     = 5
	DefaultPerSecond = 1.0
	DefaultIdle      = 10 * time.Minute
)

// Limiter is a per-key token bucket limiter. It is safe for concurrent use.
// Buckets not touched for the idle period are removed.
type Limiter struct {
	burst float64
	rate  float64 // tokens per second
	idle  time.Duration
	now   func() time.Time

	mu        sync.Mutex
	buckets   map[string]*bucket
	lastSweep time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// NewLimiter returns a limiter that allows burst requests per key and refills
// perSecond tokens a second. Buckets idle for idle are dropped.
func NewLimiter(burst int, perSecond float64, idle time.Duration) *Limiter {
	return &Limiter{
		burst:   float64(burst),
		rate:    perSecond,
		idle:    idle,
		now:     time.Now,
		buckets: map[string]*bucket{},
	}
}

// Allow takes a token for key. If none is available it returns false and how
// long until one will be.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) >= l.idle {
		l.sweep(now)
	}
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	} else if elapsed := now.Sub(b.last); elapsed > 0 {
		b.tokens = math.Min(l.burst, b.tokens+elapsed.Seconds()*l.rate)
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
	return false, wait
}

// Len reports how many buckets are held.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

func (l *Limiter) sweep(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.last) >= l.idle {
			delete(l.buckets, k)
		}
	}
	l.lastSweep = now
}

// limit wraps next so each client IP is rate limited.
func (l *Limiter) limit(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := l.Allow(clientKey(r)); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(wait)))
			writeError(w, http.StatusTooManyRequests, "too many requests, try again later")
			return
		}
		next(w, r)
	}
}

// clientKey is the host part of RemoteAddr. X-Forwarded-For is ignored on
// purpose: there is no proxy in front, so it is client-controlled.
func clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func retryAfterSeconds(d time.Duration) int {
	s := int(math.Ceil(d.Seconds()))
	if s < 1 {
		return 1
	}
	return s
}
