package main

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// Public browser endpoint. The only possible target is the separately
// provisioned, validated loopback signaling socket. Never proxy RoomService.
const rtcPrefix = "/api/media"

func rtcUpgradeRequest(r *http.Request) bool {
	return r.Method == http.MethodGet && (r.URL.Path == rtcPrefix+"/rtc" || r.URL.Path == rtcPrefix+"/rtc/v1") && websocket.IsWebSocketUpgrade(r)
}

var rtcTransport = &http.Transport{
	Proxy:                 nil,
	DialContext:           (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	ResponseHeaderTimeout: 6 * time.Second,
	MaxIdleConnsPerHost:   4, IdleConnTimeout: 30 * time.Second,
}

func (s *server) rtcEndpoint(w http.ResponseWriter, r *http.Request) {
	up := rtcUpgradeRequest(r)
	validate := r.Method == http.MethodGet && (r.URL.Path == rtcPrefix+"/rtc/validate" || r.URL.Path == rtcPrefix+"/rtc/v1/validate") && r.Header.Get("Upgrade") == ""
	if !up && !validate || r.URL.RawPath != "" || r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
		fail(w, http.StatusBadRequest, "Некорректный запрос сигнализации")
		return
	}
	if (up || r.Header.Get("Origin") != "") && !sameOrigin(r) {
		fail(w, http.StatusForbidden, "Недопустимый источник")
		return
	}
	// The DIALOG cookie is scoped to /api/. Authenticate even on a reconnect,
	// then drop the cookie before relaying. LiveKit still validates its own JWT.
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	authorized := false
	var raw string
	s.require(func(w http.ResponseWriter, _ *http.Request, a session) {
		s.voice.mu.Lock()
		lease, ok := s.voice.leases[a.uid]
		raw = s.voice.config["url"]
		s.voice.mu.Unlock()
		if !ok || lease.hash != a.hash || !time.Now().Before(lease.expires) {
			fail(w, http.StatusForbidden, "Звонок недоступен")
			return
		}
		authorized = true
	})(w, r.WithContext(ctx))
	cancel()
	if !authorized {
		return
	}
	upstream, err := url.Parse(safeVoiceURL(raw))
	if err != nil || upstream.Host == "" {
		voiceUnavailable(w)
		return
	}
	upstream.Scheme = "http"
	if up {
		// The fixed dial/header deadlines bound the handshake; net/http's
		// request/response deadlines must not truncate an upgraded call.
		ctrl := http.NewResponseController(w)
		_ = ctrl.SetReadDeadline(time.Time{})
		_ = ctrl.SetWriteDeadline(time.Time{})
	}
	resume := false
	if s.metrics != nil && up {
		flag := r.URL.Query().Get("reconnect")
		resume = flag == "1" || flag == "true"
		if resume {
			s.metrics.reconnectRequested.Add(1)
		}
	}
	proxy := &httputil.ReverseProxy{
		Transport: rtcTransport,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(upstream)
			p.Out.URL.Path = strings.TrimPrefix(r.URL.Path, rtcPrefix)
			p.Out.URL.RawPath = ""
			// Keep only the SDK's WS handshake fields. No session cookies,
			// Forwarded/X-Forwarded-*, credentials or owner data are forwarded.
			h := make(http.Header)
			if up {
				for _, k := range []string{"Sec-WebSocket-Key", "Sec-WebSocket-Version", "Sec-WebSocket-Protocol", "Sec-WebSocket-Extensions"} {
					for _, value := range p.In.Header.Values(k) {
						h.Add(k, value)
					}
				}
				h.Set("Connection", "Upgrade")
				h.Set("Upgrade", "websocket")
				h.Set("Origin", upstream.String())
			}
			p.Out.Header = h
		},
		ErrorLog: log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			if s.metrics != nil {
				s.metrics.signalErrors.Add(1)
			}
			fail(w, http.StatusBadGateway, "Сигнализация недоступна")
		},
		ModifyResponse: func(resp *http.Response) error {
			if s.metrics != nil {
				if resume && resp.StatusCode == http.StatusSwitchingProtocols {
					s.metrics.reconnectSignaled.Add(1)
				}
				if resp.StatusCode >= 500 {
					s.metrics.signalErrors.Add(1)
				}
			}
			resp.Header.Del("Set-Cookie")
			resp.Header.Del("Location")
			return nil
		},
	}
	proxy.ServeHTTP(w, r)
}
