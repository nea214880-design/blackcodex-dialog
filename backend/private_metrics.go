package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// Monitoring is opt-in and binds only to this private namespace. The normal
// HTTP router and HTTPS edge do not expose this listener.
const privateMetricsAddr = "127.0.0.1:19091"

var latencyBoundsMS = [8]int64{5, 15, 50, 100, 250, 500, 1000, 3000}

type appMetrics struct {
	status             [5]atomic.Uint64
	latency            [9]atomic.Uint64
	reconnectRequested atomic.Uint64
	reconnectSignaled  atomic.Uint64
	signalErrors       atomic.Uint64
}
type measuredResponse struct {
	http.ResponseWriter
	code int
}

func (w *measuredResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *measuredResponse) WriteHeader(code int) {
	if w.code != 0 {
		return
	}
	if code >= 200 {
		w.code = code
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *measuredResponse) Write(p []byte) (int, error) {
	if w.code == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}
func (m *appMetrics) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Do not wrap WS, including rejected upgrades. Existing WebRTC and
		// WebSocket writer interfaces and timing are preserved verbatim.
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.Header.Get("Upgrade") != "" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		capture := &measuredResponse{ResponseWriter: w}
		next.ServeHTTP(capture, r)
		code := capture.code
		if code == 0 {
			code = 200
		}
		if code >= 100 && code < 600 {
			m.status[code/100-1].Add(1)
		}
		elapsed := time.Since(start).Milliseconds()
		i := 0
		for i < len(latencyBoundsMS) && elapsed > latencyBoundsMS[i] {
			i++
		}
		m.latency[i].Add(1)
	})
}

type dialogSnapshot struct {
	RTCReconnectRequested uint64 `json:"rtc_reconnect_signaling_requested_total"`
	RTCReconnectSignaled  uint64 `json:"rtc_reconnect_signaling_upgraded_total"`
	RTCSignalErrors       uint64 `json:"rtc_signaling_upstream_errors_total"`

	Registered int64     `json:"registered"`
	Online     int       `json:"online_unique_app_ws"`
	Sockets    int       `json:"app_ws_active"`
	Opened     uint64    `json:"app_ws_opened_total"`
	DM         int64     `json:"active_dm_calls"`
	Group      int64     `json:"active_group_calls"`
	Joined     int64     `json:"call_members_joined_state"`
	HTTP       [5]uint64 `json:"http_classes_1xx_through_5xx_total"`
	Latency    [9]uint64 `json:"http_duration_counts_nonoverlapping"`
	Bounds     [8]int64  `json:"http_duration_bounds_ms"`
}

func (h *hub) metrics() (users, sockets int, opened uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ids := make(map[int64]struct{}, len(h.clients))
	for c := range h.clients {
		ids[c.uid] = struct{}{}
	}
	return len(ids), len(h.clients), h.opened
}
func (s *server) metricsSnapshot(ctx context.Context, m *appMetrics) (dialogSnapshot, error) {
	var d dialogSnapshot
	d.Online, d.Sockets, d.Opened = s.hub.metrics()
	d.Bounds = latencyBoundsMS
	d.RTCReconnectRequested = m.reconnectRequested.Load()
	d.RTCReconnectSignaled = m.reconnectSignaled.Load()
	d.RTCSignalErrors = m.signalErrors.Load()
	for i := range d.HTTP {
		d.HTTP[i] = m.status[i].Load()
	}
	for i := range d.Latency {
		d.Latency[i] = m.latency[i].Load()
	}
	const q = `
 WITH active AS (
  SELECT data FROM voice_calls WHERE NOT closed AND data->>'status'='active'
 )
 SELECT (SELECT count(*) FROM users),
        count(*) FILTER (WHERE data->>'kind'='dm'),
        count(*) FILTER (WHERE data->>'kind'='group'),
        COALESCE(sum((SELECT count(*) FROM jsonb_array_elements(
          CASE WHEN jsonb_typeof(data->'participants')='array'
               THEN data->'participants' ELSE '[]'::jsonb END
        ) AS p WHERE p->>'state'='joined')),0)::bigint
 FROM active`
	err := s.db.QueryRowContext(ctx, q).Scan(&d.Registered, &d.DM, &d.Group, &d.Joined)
	return d, err
}

func (s *server) installMetrics(handler http.Handler) (http.Handler, error) {
	enabled := os.Getenv("DIALOG_PRIVATE_METRICS")
	if enabled == "" {
		return handler, nil
	}
	if enabled != "1" || !s.deployment.public() {
		return nil, errors.New("private metrics require explicitly enabled HTTPS profile")
	}
	l, err := net.Listen("tcp4", privateMetricsAddr)
	if err != nil {
		return nil, errors.New("cannot bind isolated metrics listener")
	}
	m := new(appMetrics)
	s.metrics = m
	slot := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /snapshot", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		d, e := s.metricsSnapshot(ctx, m)
		if e != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(d)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: 2 * time.Second, MaxHeaderBytes: 4096, IdleTimeout: 2 * time.Second}
	go func() { _ = srv.Serve(l) }()
	return m.observe(handler), nil
}
