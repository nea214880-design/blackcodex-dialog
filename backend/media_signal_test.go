package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRTCSignalBudgetAndScope(t *testing.T) {
	for _, row := range []struct {
		name, path, origin string
		upgrade, deadline  bool
		code               int
	}{
		{"current-sdk", "/api/media/rtc/v1", "http://127.0.0.1:18787", true, false, 204},
		{"legacy-sdk", "/api/media/rtc", "http://127.0.0.1:18787", true, false, 204},
		{"validate", "/api/media/rtc/v1/validate", "http://127.0.0.1:18787", false, true, 204},
		{"normal-http", "/api/health", "", false, true, 204},
		{"missing-origin", "/api/media/rtc/v1", "", true, true, 204},
		{"different-origin", "/api/media/rtc/v1", "http://localhost:18787", true, false, 403},
		{"other-route", "/api/calls", "http://127.0.0.1:18787", true, true, 204},
	} {
		t.Run(row.name, func(t *testing.T) {
			called := false
			handler := guard("18787", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				if _, ok := r.Context().Deadline(); ok != row.deadline {
					t.Errorf("has request deadline = %v; want %v", ok, row.deadline)
				}
				w.WriteHeader(204)
			}))
			req := httptest.NewRequest("GET", "http://127.0.0.1:18787"+row.path, nil)
			if row.upgrade {
				req.Header.Set("Connection", "Upgrade")
				req.Header.Set("Upgrade", "websocket")
			}
			req.Header.Set("Origin", row.origin)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != row.code || called != (row.code == 204) {
				t.Fatalf("status %d, handler entered %v", rec.Code, called)
			}
		})
	}
}

func TestRTCSignalRejectsInvalidRequestsBeforeAuthorization(t *testing.T) {
	s := new(server)
	for _, row := range []struct {
		name, path, origin string
		upgrade            bool
		status             int
	}{
		{"missing-origin", "/api/media/rtc/v1", "", true, 403},
		{"foreign-origin", "/api/media/rtc/v1", "http://localhost:18787", true, 403},
		{"plain-rtc", "/api/media/rtc/v1", "http://127.0.0.1:18787", false, 400},
		{"other-route", "/api/media/other", "http://127.0.0.1:18787", true, 400},
	} {
		t.Run(row.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://127.0.0.1:18787"+row.path, nil)
			if row.upgrade {
				req.Header.Set("Connection", "Upgrade")
				req.Header.Set("Upgrade", "websocket")
			}
			if row.origin != "" {
				req.Header.Set("Origin", row.origin)
			}
			rec := httptest.NewRecorder()
			s.rtcEndpoint(rec, req)
			if rec.Code != row.status {
				t.Fatalf("status %d, want %d", rec.Code, row.status)
			}
		})
	}
}
