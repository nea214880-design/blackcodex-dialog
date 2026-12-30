package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Requires an empty, disposable local PostgreSQL DB and labeled RoomService
// fixture. No media or credential assertions can be inferred from this test.
func TestVoiceLifecyclePostgres(t *testing.T) {
	dsn := os.Getenv("DIALOG_R1_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL; see R1 verification report")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/dialog_r1_fixture" {
		t.Fatal("requires exact disposable loopback database name")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var empty bool
	if err = db.QueryRow("SELECT NOT EXISTS(SELECT 1 FROM pg_tables WHERE schemaname='public')").Scan(&empty); err != nil || !empty {
		t.Fatal("disposable test DB must be empty")
	}
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	s := &server{db: db, cookie: "dialog_r1_test", authSlots: make(chan struct{}, 4), dummy: dummyPassword()}
	if err = s.voiceBoot(); err != nil {
		t.Fatal(err)
	}
	if s.voice.config == nil {
		t.Fatal("requires dedicated RoomService test adapter")
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.routes().ServeHTTP(w, r) }))
	defer ts.Close()
	type actor struct {
		id   int64
		c    *http.Client
		conn *websocket.Conn
	}
	var out []actor
	req := func(a actor, path string, body any, want int) []byte {
		t.Helper()
		method := "GET"
		var raw []byte
		if body != nil {
			method = "POST"
			raw, _ = json.Marshal(body)
		}
		r, e := http.NewRequest(method, ts.URL+"/api/"+path, bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", ts.URL)
		res, e := a.c.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s => %d (want %d): %s", method, path, res.StatusCode, want, buf.Bytes())
		}
		return buf.Bytes()
	}
	base, _ := url.Parse(ts.URL + "/api/")
	fixturePassword := "dialog-transient-qa-2026!"
	fixtureHash, e := bcrypt.GenerateFromPassword([]byte(fixturePassword), cost)
	if e != nil {
		t.Fatal(e)
	}
	for i := 1; i <= 3; i++ {
		j, _ := cookiejar.New(nil)
		a := actor{c: &http.Client{Jar: j, Timeout: 6 * time.Second}}
		name := fmt.Sprintf("qa_%d", i)
		var outUser user
		if _, err = db.Exec("INSERT INTO users(name,username,email,password_hash,email_verification_state) VALUES($1,$1,$2,$3,'operator')", name, name+"@example.test", fixtureHash); err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(req(a, "login", map[string]string{"email": name + "@example.test", "password": fixturePassword}, 200), &outUser); err != nil {
			t.Fatal(err)
		}
		a.id = outUser.ID
		heads := http.Header{"Origin": []string{ts.URL}}
		for _, c := range j.Cookies(base) {
			heads.Add("Cookie", c.String())
		}
		a.conn, _, err = websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/api/ws", heads)
		if err != nil {
			t.Fatal(err)
		}
		defer a.conn.Close()
		out = append(out, a)
	}
	a, b, c := out[0], out[1], out[2]
	body := map[string]any{}
	cmd := func(a actor, path string, want int) { req(a, path, body, want) }
	cmd(a, fmt.Sprintf("friends/%d/request", b.id), 200)
	cmd(b, fmt.Sprintf("friends/%d/accept", a.id), 200)
	cmd(c, fmt.Sprintf("friends/%d/request", b.id), 200)
	cmd(b, fmt.Sprintf("friends/%d/accept", c.id), 200)
	start := func(a, b actor, key string) voiceCall {
		var call voiceCall
		if err = json.Unmarshal(req(a, "calls", map[string]any{"kind": "dm", "targetId": b.id, "requestId": key}, 200), &call); err != nil {
			t.Fatal(err)
		}
		return call
	}
	current := func(a actor, id int64, want string) {
		var calls struct{ Calls []voiceCall }
		if err = json.Unmarshal(req(a, "calls", nil, 200), &calls); err != nil {
			t.Fatal(err)
		}
		for _, c := range calls.Calls {
			if c.ID == id {
				if c.Status != want {
					t.Fatalf("account %d: call %d got %s want %s", a.id, id, c.Status, want)
				}
				return
			}
		}
		t.Fatalf("account %d missing call %d", a.id, id)
	}
	touch := func(a actor, id int64, action string) { cmd(a, fmt.Sprintf("calls/%d/%s", id, action), 200) }
	// Consume friendship refreshes using a barrier immediately after the known writes.
	for _, x := range []actor{a, b} {
		s.hub.notify(map[string]string{"type": "qa-barrier"}, x.id)
		for {
			var e map[string]any
			_ = x.conn.SetReadDeadline(time.Now().Add(4 * time.Second))
			if er := x.conn.ReadJSON(&e); er != nil {
				t.Fatal(er)
			}
			if e["type"] == "qa-barrier" {
				break
			}
		}
	}
	event := func(a actor) {
		t.Helper()
		var ev map[string]any
		_ = a.conn.SetReadDeadline(time.Now().Add(4 * time.Second))
		if e := a.conn.ReadJSON(&ev); e != nil || ev["type"] != "refresh" {
			t.Fatalf("WS account %d: %v %v", a.id, ev, e)
		}
	}
	x := start(a, b, "voice-test-decline")
	if x.Status != "ringing" {
		t.Fatal(x.Status)
	}
	event(a)
	event(b)
	touch(b, x.ID, "decline")
	event(a)
	event(b)
	current(a, x.ID, "declined")
	current(b, x.ID, "declined")
	var state string
	var closed bool
	if err = db.QueryRow("SELECT data->>'status',closed FROM voice_calls WHERE id=$1", x.ID).Scan(&state, &closed); err != nil || state != "declined" || !closed {
		t.Fatalf("decline not committed %s %t %v", state, closed, err)
	}
	if got := start(a, b, "voice-test-decline"); got.ID != x.ID {
		t.Fatal("duplicate idempotent start")
	}
	x = start(a, b, "voice-test-cancelled")
	touch(a, x.ID, "leave")
	current(a, x.ID, "cancelled")
	current(b, x.ID, "cancelled")
	x = start(a, b, "voice-test-busy-and-missed")
	if busy := start(c, b, "voice-test-when-busy"); busy.Status != "busy" {
		t.Fatalf("busy got %s", busy.Status)
	}
	// Age the stored ringing timestamp solely in the disposable fixture, then let
	// the real periodic sweeper make the untouched 45 second policy decision.
	if _, err = db.Exec("UPDATE voice_calls SET data=jsonb_set(data,'{createdAt}',to_jsonb(now()-interval '46 seconds')) WHERE id=$1", x.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(7 * time.Second)
	for {
		if err = db.QueryRow("SELECT data->>'status' FROM voice_calls WHERE id=$1", x.ID).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state == "missed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timeout transition didn't persist")
		}
		time.Sleep(50 * time.Millisecond)
	}
	current(a, x.ID, "missed")
	current(b, x.ID, "missed")
	x = start(a, b, "voice-test-established")
	touch(b, x.ID, "join")
	current(a, x.ID, "active")
	current(b, x.ID, "active")
	touch(a, x.ID, "leave")
	current(a, x.ID, "ended")
	current(b, x.ID, "ended")
}
