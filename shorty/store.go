// Package shorty is a small URL shortener: the demo app the agent cell works on.
package shorty

import (
	"crypto/rand"
	"errors"
	"sync"
)

// ErrNotFound is returned when a code has no link.
var ErrNotFound = errors.New("shorty: code not found")

const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// Store keeps links in memory. It is safe for concurrent use.
type Store struct {
	mu    sync.RWMutex
	links map[string]string
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{links: map[string]string{}} }

// Save stores url under a new random 7-character code and returns the code.
func (s *Store) Save(url string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for range 5 {
		code, err := newCode(7)
		if err != nil {
			return "", err
		}
		if _, taken := s.links[code]; !taken {
			s.links[code] = url
			return code, nil
		}
	}
	return "", errors.New("shorty: could not find a free code")
}

// Lookup returns the URL stored under code.
func (s *Store) Lookup(code string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	url, ok := s.links[code]
	if !ok {
		return "", ErrNotFound
	}
	return url, nil
}

func newCode(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b), nil
}
