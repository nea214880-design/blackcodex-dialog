package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPrivateMetricsUsesOnlyStatusAndBuckets(t *testing.T) {
	m := &appMetrics{}
	h := m.observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/example/fixture", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/static.js", nil))
	ws := httptest.NewRequest("GET", "/api/ws", nil)
	ws.Header.Set("Upgrade", "websocket")
	h.ServeHTTP(httptest.NewRecorder(), ws)
	if n := m.status[3].Load(); n != 1 {
		t.Fatalf("expected one scoped HTTP sample, got %d", n)
	}
	var sum uint64
	for i := range m.latency {
		sum += m.latency[i].Load()
	}
	if sum != 1 {
		t.Fatalf("duration count %d", sum)
	}
}
func TestPrivateMetricsUniqueWSAccounts(t *testing.T) {
	h := &hub{}
	h.add(&socket{session: session{uid: 7}})
	h.add(&socket{session: session{uid: 7}})
	h.add(&socket{session: session{uid: 9}})
	n, c, ever := h.metrics()
	if n != 2 || c != 3 || ever != 3 {
		t.Fatalf("%d %d %d", n, c, ever)
	}
}
func TestPrivateMetricsProfileOptIn(t *testing.T) {
	s := &server{}
	h := http.NewServeMux()
	t.Setenv("DIALOG_PRIVATE_METRICS", "")
	if got, e := s.installMetrics(h); got != h || e != nil {
		t.Fatalf("default must leave router untouched: %v", e)
	}
	t.Setenv("DIALOG_PRIVATE_METRICS", "1")
	if _, e := s.installMetrics(h); e == nil {
		t.Fatal("must not start private collector outside HTTPS profile")
	}
}
