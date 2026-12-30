package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPublicOriginConfig(t *testing.T) {
	for _, x := range []struct {
		mode, url string
		ok        bool
	}{
		{"", "", true}, {"local", "", true}, {"public-https", "", false}, {"", "https://dialog.example", false}, {"public-https", "http://dialog.example", false}, {"public-https", "https://dialog.example", true}, {"public-https", "https://dialog.example:8443", true}, {"public-https", "https://dialog.example:443", false}, {"public-https", "https://dialog.example/?a=b", false}, {"public-https", "https://127.0.0.1:8080", false}, {"typo", "", false},
	} {
		t.Setenv("DIALOG_PROFILE", x.mode)
		t.Setenv("DIALOG_PUBLIC_ORIGIN", x.url)
		_, e := deploymentFromEnv()
		if (e == nil) != x.ok {
			t.Fatalf("profile %q origin %q: expected valid=%v", x.mode, x.url, x.ok)
		}
	}
}
func TestPublicWSSContract(t *testing.T) {
	p := deploymentProfile{"https://dialog.test", "dialog.test"}
	run := func(host, origin, proto, ip, peer string) (int, string) {
		h := p.guard("18787", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if websocketOrigin(r) != "wss://dialog.test" {
				t.Fatal("wrong client WS origin")
			}
			w.WriteHeader(204)
		}))
		r := httptest.NewRequest("GET", "http://"+host+"/api/ws", nil)
		r.Host = host
		r.RemoteAddr = peer
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Forwarded-Proto", proto)
		r.Header.Set("X-Real-IP", ip)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Header().Get("Content-Security-Policy")
	}
	good := []string{"dialog.test", "https://dialog.test", "https", "192.0.2.10", "127.0.0.1:50000"}
	status, csp := run(good[0], good[1], good[2], good[3], good[4])
	if status != 204 || !strings.Contains(csp, "wss://dialog.test;") || strings.Contains(csp, " ws://") {
		t.Fatal(status, csp)
	}
	for i, bad := range []string{"other.test", "https://other.test", "http", "", "192.0.2.1:1234"} {
		v := append([]string{}, good...)
		v[i] = bad
		status, _ := run(v[0], v[1], v[2], v[3], v[4])
		if status != 403 {
			t.Fatalf("field %d: %d", i, status)
		}
	}
}
func TestPublicCookieAndRegistration(t *testing.T) {
	s := server{deployment: deploymentProfile{"https://dialog.test", "dialog.test"}, cookie: "__Secure-dialog_session"}
	for _, n := range []int{600, -1} {
		w := httptest.NewRecorder()
		s.setCookie(w, "", n)
		cookies := w.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatal("missing cookie")
		}
		c := cookies[0]
		if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Domain != "" || c.Path != "/api/" || c.MaxAge != n {
			t.Fatal("cookie properties")
		}
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "https://dialog.test/api/register", strings.NewReader("{}"))
	s.auth(w, r)
	if w.Code != 403 {
		t.Fatal("registration must be closed before db")
	}
}
func TestPublicLoginBudget(t *testing.T) {
	var l loginIPLimiter
	now := time.Unix(100, 0)
	for n := 0; n < 20; n++ {
		if !l.allow(now, "2001:db8:1::1") {
			t.Fatal(n)
		}
	}
	if l.allow(now, "2001:db8:1::2") || !l.allow(now, "2001:db8:2::1") || !l.allow(now.Add(time.Minute), "2001:db8:1::2") {
		t.Fatal("per-prefix or rollover")
	}
}
func TestProvisionValidation(t *testing.T) {
	a, e := readAccount(strings.NewReader(`{"name":" Test ","username":"@MyHandle","email":"QA@Example.invalid","password":"testing-only"}`))
	if e != nil || a.Name != "Test" || a.Username != "myhandle" || a.Email != "qa@example.invalid" {
		t.Fatal("normalization")
	}
	for _, in := range []string{"{}", strings.Repeat("x", 8193), `{"name":"Test","username":"valid","email":"qa@example.invalid","password":"test"}`, `{"unexpected":"field"}`} {
		if _, e := readAccount(strings.NewReader(in)); e == nil {
			t.Fatal("expected invalid input")
		}
	}
}
