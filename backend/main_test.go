package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalRequestPolicy(t *testing.T) {
	handler := guard("18780", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	const host = "127.0.0.1:18780"
	const origin = "http://" + host
	for _, c := range []struct {
		method, path, host, origin, content string
		want                                int
	}{
		{"GET", "/api/me", host, "", "", 204},
		{"GET", "/api/ws", host, origin, "", 204},
		{"GET", "/api/ws", host, "", "", 403},
		{"POST", "/api/logout", host, "", "application/json", 403},
		{"POST", "/api/register", host, origin, "text/plain", 415},
		{"PATCH", "/api/me", host, origin, "application/json; charset=utf-8", 204},
		{"GET", "/api/me", "example.test:18780", "", "", 403},
		{"POST", "/api/register", host, "http://localhost:18780", "application/json", 403},
	} {
		r := httptest.NewRequest(c.method, "http://"+c.host+c.path, nil)
		r.Header.Set("Origin", c.origin)
		r.Header.Set("Content-Type", c.content)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%+v: got %d", c, w.Code)
		}
	}
}
func TestProfileLimits(t *testing.T) {
	for _, c := range []struct {
		u  user
		ok bool
	}{
		{user{Name: strings.Repeat("Я", 64), Username: "User_1", Bio: strings.Repeat("я", 240)}, true},
		{user{Name: " ", Username: "user_1"}, false},
		{user{Name: "Иван", Username: "user_1", Bio: strings.Repeat("я", 241)}, false},
		{user{Name: "Иван", Username: "a"}, false},
	} {
		if validProfile(httptest.NewRecorder(), &c.u) != c.ok {
			t.Fatal(c.u)
		}
	}
}
func TestSessionCookie(t *testing.T) {
	s := server{cookie: "dialog_18780"}
	w := httptest.NewRecorder()
	s.setCookie(w, token(), 604800)
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/" || c.Domain != "" || c.MaxAge != 604800 || len(c.Value) != 64 {
		t.Fatal("unexpected session cookie policy")
	}
}

func TestNormalizedHandle(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{" user_1 ", "user_1"}, {" @Name-1\t", "name-1"}, {"abc", "abc"},
		{" @USER_Abc ", "user_abc"}, {strings.Repeat("Z", 32), strings.Repeat("z", 32)},
		{"", ""}, {"@", ""}, {"@ab", ""}, {"@@name", ""}, {"@ name", ""},
		{"Имя", ""}, {"Key", ""}, {"x.y", ""}, {strings.Repeat("a", 33), ""},
	} {
		if got := normalizeHandle(tc.raw); got != tc.want {
			t.Errorf("%q: got %q; want %q", tc.raw, got, tc.want)
		}
	}
}
func TestRegistrationNeedsHandle(t *testing.T) {
	policy := filepath.Join(t.TempDir(), "registration")
	if e := os.WriteFile(policy, []byte("open\n"), 0600); e != nil {
		t.Fatal(e)
	}
	s := server{authSlots: make(chan struct{}, 1), registration: newSignupControl(policy)}
	r := httptest.NewRequest("POST", "http://127.0.0.1:18780/api/register", strings.NewReader(`{"name":"Тест","email":"lab@example.test","password":"testing-only"}`))
	w := httptest.NewRecorder()
	s.auth(w, r)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "Имя пользователя") {
		t.Fatalf("expected username validation, got %d: %s", w.Code, w.Body.String())
	}
}
