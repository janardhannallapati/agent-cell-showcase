package shorty

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

// Handler serves the API:
//
//	POST /links      {"url": "https://..."}  -> 201 {"code": "...", "short": "/r/..."}
//	GET  /r/{code}                           -> 302 to the stored URL, or 404
//
// POST /links is limited per client IP (burst 5, 1 token a second); over the
// limit it answers 429 with Retry-After. GET /r/{code} is not limited.
func Handler(s *Store) http.Handler {
	return HandlerWithLimiter(s, NewLimiter(DefaultBurst, DefaultPerSecond, DefaultIdle))
}

// HandlerWithLimiter is Handler with l limiting POST /links.
func HandlerWithLimiter(s *Store, l *Limiter) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /links", l.limit(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "body must be JSON with a url field")
			return
		}
		u, err := url.Parse(in.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeError(w, http.StatusBadRequest, "url must be an absolute http or https URL")
			return
		}
		code, err := s.Save(u.String())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not save the link")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"code": code, "short": "/r/" + code})
	}))
	mux.HandleFunc("GET /r/{code}", func(w http.ResponseWriter, r *http.Request) {
		target, err := s.Lookup(r.PathValue("code"))
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "no link with that code")
			return
		}
		http.Redirect(w, r, target, http.StatusFound)
	})
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
