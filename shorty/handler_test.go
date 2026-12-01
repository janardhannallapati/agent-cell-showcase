package shorty

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func post(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/links", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCreateThenRedirect(t *testing.T) {
	h := Handler(NewStore())
	rec := post(t, h, `{"url":"https://example.com/a"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", rec.Code)
	}
	var out struct{ Code, Short string }
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out.Code) != 7 || out.Short != "/r/"+out.Code {
		t.Fatalf("unexpected response %+v", out)
	}
	get := httptest.NewRecorder()
	h.ServeHTTP(get, httptest.NewRequest(http.MethodGet, out.Short, nil))
	if get.Code != http.StatusFound || get.Header().Get("Location") != "https://example.com/a" {
		t.Fatalf("redirect: got %d to %q", get.Code, get.Header().Get("Location"))
	}
}

func TestRejectsBadURLs(t *testing.T) {
	h := Handler(NewStore())
	for _, body := range []string{`{}`, `not json`, `{"url":"ftp://x"}`, `{"url":"/relative"}`, `{"url":"javascript:alert(1)"}`} {
		if rec := post(t, h, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", body, rec.Code)
		}
	}
}

func TestUnknownCodeIs404(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler(NewStore()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/r/nope123", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
}
