package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Functional assertions with synthetic accounts, dedicated PostgreSQL, and a
// RoomService fixture which never issues media tokens. Not a media pass.
func TestEyePostgres(t *testing.T) {
	dsn := os.Getenv("DIALOG_04_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Hostname() != "127.0.0.1" || u.Path != "/postgres" {
		t.Fatal("requires exact isolated loopback DB")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var empty bool
	if e = db.QueryRow("SELECT NOT EXISTS(SELECT 1 FROM pg_tables WHERE schemaname='public')").Scan(&empty); e != nil || !empty {
		t.Fatal("fixture refuses nonempty database")
	}
	if e = migrate(db); e != nil {
		t.Fatal(e)
	}
	s := &server{db: db, cookie: "dialog_fixture_04", authSlots: make(chan struct{}, 4), dummy: dummyPassword()}
	if e = s.voiceBoot(); e != nil || s.voice.config == nil {
		t.Fatal("requires test RoomService", e)
	}
	srv := httptest.NewServer(s.routes())
	defer srv.Close()
	type actor struct {
		ID int64
		c  *http.Client
	}
	req := func(a actor, path string, v any, want int) []byte {
		t.Helper()
		if v == nil {
			v = nil
		}
		var body []byte
		method := "GET"
		if v != nil {
			body, _ = json.Marshal(v)
			method = "POST"
		}
		r, e := http.NewRequest(method, srv.URL+"/api/"+path, bytes.NewReader(body))
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", srv.URL)
		res, e := a.c.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		out, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s %s => %d (want %d): %s", method, path, res.StatusCode, want, out)
		}
		return out
	}
	var users [5]actor
	fixturePassword := "dialog-qa-transient-only-0.4!"
	fixtureHash, e := bcrypt.GenerateFromPassword([]byte(fixturePassword), cost)
	if e != nil {
		t.Fatal(e)
	}
	for i := range users {
		jar, _ := cookiejar.New(nil)
		users[i].c = &http.Client{Jar: jar, Timeout: 6 * time.Second}
		name := fmt.Sprintf("eye_test_%d", i)
		var usr user
		if _, e = db.Exec("INSERT INTO users(name,username,email,password_hash,email_verification_state) VALUES($1,$1,$2,$3,'operator')", name, name+"@example.test", fixtureHash); e != nil {
			t.Fatal(e)
		}
		if e = json.Unmarshal(req(users[i], "login", map[string]string{"email": name + "@example.test", "password": fixturePassword}, 200), &usr); e != nil || usr.ID == 0 {
			t.Fatal(e)
		}
		users[i].ID = usr.ID
	}
	a, b, c, d, outsider := users[0], users[1], users[2], users[3], users[4]
	emptyJSON := map[string]any{}
	friend := func(x, y actor) {
		req(x, fmt.Sprintf("friends/%d/request", y.ID), emptyJSON, 200)
		req(y, fmt.Sprintf("friends/%d/accept", x.ID), emptyJSON, 200)
	}
	friend(a, b)
	friend(a, c)
	friend(b, d)
	dm := fmt.Sprintf("messages/%d", b.ID)
	req(a, dm, map[string]any{"text": "private-original-fixture"}, 200)
	var originalMsg int64
	if e = db.QueryRow("SELECT id FROM messages WHERE body='private-original-fixture'").Scan(&originalMsg); e != nil {
		t.Fatal(e)
	}
	rx := fmt.Sprintf("%s/%d/reactions", dm, originalMsg)
	req(a, rx, map[string]string{"emoji": "👍", "requestId": "reaction_replay_001"}, 200)
	replay := req(a, rx, map[string]string{"emoji": "👍", "requestId": "reaction_replay_001"}, 200)
	if !bytes.Contains(replay, []byte("👍")) {
		t.Fatal("duplicate toggle changed reaction")
	}
	req(a, rx, map[string]string{"emoji": "❤️", "requestId": "reaction_replay_001"}, 409)
	replacement := req(a, rx, map[string]string{"emoji": "❤️", "requestId": "reaction_swap_002"}, 200)
	if bytes.Contains(replacement, []byte("👍")) || !bytes.Contains(replacement, []byte("❤️")) {
		t.Fatal("reaction not replaced")
	}
	req(a, rx, map[string]string{"emoji": "❤️", "requestId": "reaction_remove_003"}, 200)
	var reactionCount int
	if e = db.QueryRow("SELECT count(*) FROM dm_reactions WHERE message_id=$1", originalMsg).Scan(&reactionCount); e != nil || reactionCount != 0 {
		t.Fatal("reaction removal", e)
	}
	// Two browser-equivalent clients race for one account; SQL still keeps one.
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for _, emoji := range []string{"👍", "❤️"} {
		wg.Add(1)
		go func(emoji string) {
			defer wg.Done()
			raw, _ := json.Marshal(map[string]string{"emoji": emoji})
			r, _ := http.NewRequest("POST", srv.URL+"/api/"+rx, bytes.NewReader(raw))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", srv.URL)
			resp, err := a.c.Do(r)
			if err != nil {
				statuses <- 0
				return
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			statuses <- resp.StatusCode
		}(emoji)
	}
	wg.Wait()
	close(statuses)
	for st := range statuses {
		if st != 200 {
			t.Fatalf("concurrent status %d", st)
		}
	}
	if e = db.QueryRow("SELECT count(*) FROM dm_reactions WHERE message_id=$1", originalMsg).Scan(&reactionCount); e != nil || reactionCount != 1 {
		t.Fatal("one reaction invariant", e)
	}

	var call voiceCall
	callReq := map[string]any{"kind": "dm", "mode": "video", "targetId": b.ID, "requestId": "call_eye_test0001"}
	if e = json.Unmarshal(req(a, "calls", callReq, 200), &call); e != nil || call.Mode != "video" || call.ID == 0 {
		t.Fatal(e)
	}
	route := fmt.Sprintf("calls/%d/", call.ID)
	req(a, route+"token", emptyJSON, 409)
	req(b, route+"join", emptyJSON, 200)
	req(outsider, route+"join", emptyJSON, 403)
	req(a, route+"invite", map[string]any{"userIds": []int64{c.ID, c.ID}}, 409)
	req(a, route+"invite", map[string]any{"userIds": []int64{c.ID}}, 200)
	var pending struct{ Calls []voiceCall }
	raw := req(c, "calls", nil, 200)
	if e = json.Unmarshal(raw, &pending); e != nil || len(pending.Calls) != 1 {
		t.Fatalf("pending call: %v", e)
	}
	pc := pending.Calls[0]
	if !pc.InviteOnly || pc.Target != 0 || pc.Kind != "group" || pc.InviterID != a.ID || pc.Room != "" || len(pc.Participants) != 2 {
		t.Fatalf("unsafe invite projection %+v", pc)
	}
	if bytes.Contains(raw, []byte("privateInvite")) || bytes.Contains(raw, []byte("privateOriginalDM")) {
		t.Fatal("internal fields escaped")
	}
	req(c, route+"token", emptyJSON, 403)
	req(c, fmt.Sprintf("calls/history?kind=dm&targetId=%d", a.ID), nil, 200)
	req(c, fmt.Sprintf("messages/%d", b.ID), nil, 403)
	before, e := s.voiceRead(t.Context(), "SELECT data FROM voice_calls WHERE id=$1", call.ID)
	if e != nil || len(before) != 1 {
		t.Fatal(e)
	}
	raw = req(c, route+"join", emptyJSON, 200)
	var promoted voiceCall
	if e = json.Unmarshal(raw, &promoted); e != nil || promoted.ID != call.ID || promoted.Kind != "group" || promoted.Target < 1 || promoted.GroupContext != promoted.Target || promoted.Started == nil || promoted.AcceptedAt == nil {
		t.Fatalf("promote: %s (%v)", raw, e)
	}
	after, e := s.voiceRead(t.Context(), "SELECT data FROM voice_calls WHERE id=$1", call.ID)
	if e != nil || len(after) != 1 || after[0].Room != before[0].Room || joinedVoice(&after[0]) != 3 {
		t.Fatal("room changed", e)
	}
	group := fmt.Sprintf("groups/%d", promoted.Target)
	if after[0].PromotedAt == nil || !promoted.Created.Equal(*after[0].PromotedAt) || !promoted.Started.Equal(*after[0].PromotedAt) || !promoted.AcceptedAt.Equal(*after[0].PromotedAt) {
		t.Fatal("group event exposed earlier personal timing")
	}
	if bytes.Contains(req(c, group+"/messages", nil, 200), []byte("private-original-fixture")) {
		t.Fatal("private message in group")
	}
	if !bytes.Contains(req(a, dm, nil, 200), []byte("private-original-fixture")) {
		t.Fatal("original DM lost")
	}
	privateHist := req(b, fmt.Sprintf("calls/history?kind=dm&targetId=%d", a.ID), nil, 200)
	if bytes.Contains(privateHist, []byte("groupContextId")) || !bytes.Contains(privateHist, []byte("durationSeconds")) || bytes.Contains(privateHist, []byte("privatePromotedAt")) {
		t.Fatalf("private history projection: %s", privateHist)
	}
	req(c, fmt.Sprintf("groups/%d", promoted.Target), nil, 200)
	req(outsider, fmt.Sprintf("calls/history?kind=group&targetId=%d", promoted.Target), nil, 403)
	req(b, route+"invite", map[string]any{"userIds": []int64{d.ID}}, 403) // outside existing group, non-owner.
	friend(a, d)
	req(a, route+"invite", map[string]any{"userIds": []int64{d.ID}}, 200)
	req(d, route+"decline", emptyJSON, 200)
	req(a, route+"heartbeat", emptyJSON, 200)
	req(a, group+"/remove", map[string]any{"userId": c.ID}, 200)
	req(c, route+"token", emptyJSON, 403)
	req(a, route+"heartbeat", emptyJSON, 200)
	req(b, route+"leave", emptyJSON, 200)
	req(a, route+"leave", emptyJSON, 200)
	history := req(a, fmt.Sprintf("calls/history?kind=group&targetId=%d", promoted.Target), nil, 200)
	if !strings.Contains(string(history), "durationSeconds") || !strings.Contains(string(history), "ended") {
		t.Fatal("group history did not persist")
	}
	var v int
	if e = db.QueryRow("SELECT max(version) FROM dialog_migrations").Scan(&v); e != nil || v != 8 {
		t.Fatalf("schema %d: %v", v, e)
	}
}
