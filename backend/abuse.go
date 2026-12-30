package main

import (
	"net/http"
	"regexp"
	"sync"
	"time"
)

type actionKey struct {
	uid  int64
	kind uint8
}
type actionLimiter struct {
	mu   sync.Mutex
	end  time.Time
	used map[actionKey]uint16
}

var sendPath = regexp.MustCompile("^/api/(messages/[0-9]+|groups/[0-9]+/messages)$")
var friendRequestPath = regexp.MustCompile("^/api/friends/[0-9]+/request$")

func actionBudget(r *http.Request) (uint8, uint16) {
	if r.Method != http.MethodPost {
		return 0, 0
	}
	switch {
	case r.URL.Path == "/api/me/password":
		return 1, 6
	case r.URL.Path == "/api/calls":
		return 2, 24
	case friendRequestPath.MatchString(r.URL.Path):
		return 3, 30
	case sendPath.MatchString(r.URL.Path):
		return 4, 120
	}
	return 0, 0
}
func (l *actionLimiter) allow(now time.Time, key actionKey, max uint16) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.end) {
		l.end = now.Add(time.Minute)
		l.used = make(map[actionKey]uint16)
	}
	n, ok := l.used[key]
	if n >= max || !ok && len(l.used) >= 4096 {
		return false
	}
	l.used[key] = n + 1
	return true
}
func (s *server) limitAction(w http.ResponseWriter, r *http.Request, a session) bool {
	k, m := actionBudget(r)
	if m == 0 || s.actions.allow(time.Now(), actionKey{a.uid, k}, m) {
		return false
	}
	w.Header().Set("Retry-After", "60")
	fail(w, http.StatusTooManyRequests, "Слишком много действий. Попробуйте чуть позже.")
	return true
}
