package main

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestActionBudgetPerOwnerAndAction(t *testing.T) {
	var l actionLimiter
	now := time.Unix(500, 0)
	k := actionKey{7, 2}
	for i := 0; i < 24; i++ {
		if !l.allow(now, k, 24) {
			t.Fatal(i)
		}
	}
	if l.allow(now, k, 24) || !l.allow(now, actionKey{8, 2}, 24) || !l.allow(now, actionKey{7, 4}, 24) || !l.allow(now.Add(time.Minute), k, 24) {
		t.Fatal("budget boundary")
	}
	for _, p := range []string{"/api/calls/7/heartbeat", "/api/calls/7/token", "/api/calls/7/leave", "/api/friends/7/accept"} {
		if _, m := actionBudget(httptest.NewRequest("POST", p, nil)); m != 0 {
			t.Fatal(p)
		}
	}
}
func TestSocketBudgetRelease(t *testing.T) {
	var h hub
	for i := 0; i < 12; i++ {
		if !h.reserve(1) {
			t.Fatal(i)
		}
	}
	if h.reserve(1) || !h.reserve(2) {
		t.Fatal("budget isolation")
	}
	h.release(1)
	if !h.reserve(1) {
		t.Fatal("slot not returned")
	}
}
