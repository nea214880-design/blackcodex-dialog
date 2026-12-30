package main

import (
	"crypto/sha256"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// No HTTP configuration route. The operator writes one regular file by
// same-directory atomic rename; the app's bind mount of that directory is
// read-only. Its trust boundary is the operator/host, not a requester.
type signupControl struct {
	path        string
	active      chan struct{}
	mu          sync.Mutex
	until       time.Time
	admitted    uint8
	ip, account map[[32]byte]uint8
}

func newSignupControl(path string) *signupControl {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		path = ""
	}
	return &signupControl{path: path, active: make(chan struct{}, 1)}
}
func (s *signupControl) open() bool {
	if s == nil || s.path == "" {
		return false
	}
	info, e := os.Lstat(s.path)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&022 != 0 || info.Size() != 5 {
		return false
	}
	f, e := os.Open(s.path)
	if e != nil {
		return false
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !opened.Mode().IsRegular() || opened.Mode().Perm()&022 != 0 || !os.SameFile(info, opened) {
		return false
	}
	data, e := io.ReadAll(io.LimitReader(f, 6))
	return e == nil && string(data) == "open\n"
}
func (s *signupControl) roll(now time.Time) {
	if !now.Before(s.until) {
		s.until = now.Add(time.Minute)
		s.admitted = 0
		s.ip = make(map[[32]byte]uint8)
		s.account = make(map[[32]byte]uint8)
	}
}
func (s *signupControl) allowIP(now time.Time, raw string) bool {
	k, ok := clientIPKey(raw)
	if !ok {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roll(now)
	if s.ip[k] >= 3 || s.admitted >= 12 {
		return false
	}
	s.ip[k]++
	s.admitted++
	return true
}
func (s *signupControl) allowAccount(now time.Time, email, username string) bool {
	a := sha256.Sum256([]byte("email\x00" + email))
	b := sha256.Sum256([]byte("username\x00" + username))
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roll(now)
	if s.account[a] >= 2 || s.account[b] >= 2 || len(s.account) >= 48 {
		return false
	}
	s.account[a]++
	s.account[b]++
	return true
}
func authTooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	fail(w, http.StatusTooManyRequests, "Попробуйте ещё раз позже")
}
func registrationClosed(w http.ResponseWriter) {
	fail(w, http.StatusForbidden, "Регистрация на этом сервере закрыта")
}
