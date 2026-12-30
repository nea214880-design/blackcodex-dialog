package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAuthLimiterAccountWindow(t *testing.T) {
	var l authLimiter
	now := time.Unix(100, 0)
	for i := 0; i < 8; i++ {
		if !l.allow(now, "one@example.invalid") {
			t.Fatal("normal allowance denied")
		}
	}
	if l.allow(now, "one@example.invalid") {
		t.Fatal("account budget was not enforced")
	}
	if !l.allow(now, "two@example.invalid") {
		t.Fatal("account budget crossed identities")
	}
	if !l.allow(now.Add(time.Minute), "one@example.invalid") {
		t.Fatal("expired budget not reset")
	}
}
func TestAuthLimiterConcurrentGlobalWindow(t *testing.T) {
	var l authLimiter
	var wg sync.WaitGroup
	var total atomic.Int32
	now := time.Unix(100, 0)
	for i := 0; i < 80; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if l.allow(now, fmt.Sprintf("user%d@example.invalid", i)) {
				total.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if total.Load() != 60 || len(l.accounts) != 60 {
		t.Fatalf("global bound: %d allowed, %d stored", total.Load(), len(l.accounts))
	}
}
