package server

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
)

const cookieHandoffTTL = 30 * time.Second

type pendingCookieEntry struct {
	cookie    http.Cookie
	expiresAt time.Time
}

type cookieStore struct {
	mu      sync.Mutex
	entries map[string]pendingCookieEntry
}

func (s *cookieStore) put(c http.Cookie) (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf[:])
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = make(map[string]pendingCookieEntry)
	}
	// Prune expired entries opportunistically.
	for k, v := range s.entries {
		if now.After(v.expiresAt) {
			delete(s.entries, k)
		}
	}
	s.entries[token] = pendingCookieEntry{
		cookie:    c,
		expiresAt: now.Add(cookieHandoffTTL),
	}
	return token, nil
}

func (s *cookieStore) take(token string) (http.Cookie, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[token]
	if !ok {
		return http.Cookie{}, false
	}
	delete(s.entries, token)
	if time.Now().After(entry.expiresAt) {
		return http.Cookie{}, false
	}
	return entry.cookie, true
}

func (a *App) handleCookie(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("t")
	if token == "" {
		http.Error(w, "missing token", http.StatusBadRequest)
		return
	}
	c, ok := a.cookies.take(token)
	if !ok {
		http.Error(w, "invalid or expired token", http.StatusNotFound)
		return
	}
	http.SetCookie(w, &c)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
