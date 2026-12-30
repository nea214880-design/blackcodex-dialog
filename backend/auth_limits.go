package main

import (
	"crypto/sha256"
	"sync"
	"time"
)

// Local single-process guard. The global bucket also bounds work when
// addresses change; account keys are not written to logs or kept as plaintext.
type authWindow struct {
	end  time.Time
	used uint16
}
type authLimiter struct {
	mu       sync.Mutex
	global   authWindow
	accounts map[[32]byte]authWindow
}

func (l *authLimiter) allow(now time.Time, address string) bool {
	key := sha256.Sum256([]byte(address))
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.global.end) {
		l.global = authWindow{end: now.Add(time.Minute)}
		l.accounts = make(map[[32]byte]authWindow)
	}
	if l.global.used >= 60 {
		return false
	}
	a := l.accounts[key]
	if a.used >= 8 {
		return false
	}
	l.global.used++
	a.used++
	l.accounts[key] = a
	return true
}
