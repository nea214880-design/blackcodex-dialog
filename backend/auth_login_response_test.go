package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A denied admission is an ordinary error response, not an empty success.
// Pre-set the guard state without making repeated requests; no database needed.
func TestLoginLocalAdmissionResponse(t *testing.T) {
	s := new(server)
	s.authLimit.global = authWindow{end: time.Now().Add(time.Hour), used: 60}

	req := httptest.NewRequest(http.MethodPost, "http://localhost:9090/api/login",
		strings.NewReader(`{"email":"fixture@example.invalid","password":"unit-only"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:9090")
	rec := httptest.NewRecorder()
	guard("9090", s.routes()).ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("denied admission: status=%d, Retry-After=%q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("unexpected cookie on denied admission")
	}
	var result struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Error == "" {
		t.Fatal("missing JSON error on denied admission")
	}
}
