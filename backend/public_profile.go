package main

// Only an explicitly configured origin may use TLS termination at the isolated
// loopback edge. No forwarding header chooses the origin, port or upstream.
import (
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type deploymentProfile struct{ origin, host string }
type profileContextKey struct{}

func (p deploymentProfile) public() bool { return p.origin != "" }
func (p deploymentProfile) cookieName(port string) string {
	if p.public() {
		return "__Secure-dialog_session"
	}
	return "dialog_" + port
}
func deploymentFromEnv() (deploymentProfile, error) {
	var p deploymentProfile
	mode, raw := os.Getenv("DIALOG_PROFILE"), os.Getenv("DIALOG_PUBLIC_ORIGIN")
	if (mode == "" || mode == "local") && raw == "" {
		return p, nil
	}
	bad := errors.New("invalid deployment configuration: require an explicit public-https profile and canonical HTTPS DNS origin")
	if mode != "public-https" {
		return p, bad
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || raw != "https://"+u.Host || u.Host == "" || u.Host != strings.ToLower(u.Host) {
		return p, bad
	}
	h := u.Hostname()
	labels := strings.Split(h, ".")
	if len(h) > 253 || len(labels) < 2 || net.ParseIP(h) != nil {
		return p, bad
	}
	for _, l := range labels {
		if len(l) == 0 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return p, bad
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return p, bad
			}
		}
	}
	if u.Host != h {
		port, e := strconv.ParseUint(u.Port(), 10, 16)
		if e != nil || port == 0 || port == 443 || u.Host != net.JoinHostPort(h, strconv.FormatUint(port, 10)) {
			return p, bad
		}
	}
	return deploymentProfile{origin: raw, host: u.Host}, nil
}
func (p deploymentProfile) allowedRequest(port string, r *http.Request) bool {
	if !p.public() {
		h, pp, e := net.SplitHostPort(r.Host)
		return e == nil && pp == port && (h == "127.0.0.1" || h == "localhost" || h == "::1")
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	values := r.Header.Values("X-Real-IP")
	if len(values) != 1 {
		return false
	}
	addr, err := netip.ParseAddr(values[0])
	return err == nil && addr.Zone() == "" && r.Host == p.host && len(r.Header.Values("X-Forwarded-Proto")) == 1 && r.Header.Get("X-Forwarded-Proto") == "https"
}
func websocketOrigin(r *http.Request) string {
	p, _ := r.Context().Value(profileContextKey{}).(deploymentProfile)
	if p.public() {
		return "wss://" + p.host
	}
	return "ws://" + r.Host
}

type loginIPLimiter struct {
	mu    sync.Mutex
	until time.Time
	used  map[[32]byte]uint8
}

// Single process only. No raw addresses retained. IPv6 counts a /64 together.
// Bound cardinality and fail closed at capacity. Not a distributed anti-DDoS system.
func clientIPKey(raw string) ([32]byte, bool) {
	ip, err := netip.ParseAddr(raw)
	if err != nil || ip.Zone() != "" {
		return [32]byte{}, false
	}
	ip = ip.Unmap()
	if ip.Is6() {
		ip = netip.PrefixFrom(ip, 64).Masked().Addr()
	}
	return sha256.Sum256(ip.AsSlice()), true
}
func (l *loginIPLimiter) allow(now time.Time, raw string) bool {
	k, ok := clientIPKey(raw)
	if !ok {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.until) {
		l.until = now.Add(time.Minute)
		l.used = make(map[[32]byte]uint8)
	}
	n, exists := l.used[k]
	if n >= 20 || !exists && len(l.used) >= 4096 {
		return false
	}
	l.used[k] = n + 1
	return true
}
