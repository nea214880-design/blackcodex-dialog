package main

// Copied into a temporary backend by auth-pg-https.py. Actual handlers, PostgreSQL and verified test TLS; mail is in-memory fake only.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type guardMailFixture struct{ kind, email, token string }
type guardFakeMail struct{ m chan guardMailFixture }

func (f *guardFakeMail) Send(ctx context.Context, kind, email, token string) error {
	select {
	case f.m <- guardMailFixture{kind, email, token}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type guardLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *guardLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *guardLog) text() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

type guardResponse struct {
	status  int
	body    []byte
	cookies []*http.Cookie
	header  http.Header
}

func TestGuardianPGIntegration(t *testing.T) {
	dsn := os.Getenv("DIALOG_GUARD_TEST_DSN")
	legacy := os.Getenv("DIALOG_GUARD_TEST_PASS")
	if dsn == "" || legacy == "" {
		t.Skip("requires disposable schema7 restore fixture")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Hostname() != "127.0.0.1" || u.Path != "/guarded" {
		t.Fatal("wrong disposable database")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal("open disposable db")
	}
	defer db.Close()
	db.SetMaxOpenConns(12)
	scalar := func(q string, args ...any) int {
		t.Helper()
		var n int
		if db.QueryRow(q, args...).Scan(&n) != nil {
			t.Fatal("SQL assertion query")
		}
		return n
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(q, args...); e != nil {
			t.Fatal("SQL fixture update")
		}
	}
	if scalar("SELECT max(version) FROM dialog_migrations") != 7 || scalar("SELECT count(*) FROM users") != 2 {
		t.Fatal("not a restored schema7 fixture")
	}
	if migrate(db) != nil || scalar("SELECT max(version) FROM dialog_migrations") != 8 {
		t.Fatal("schema007 to008 migration failed")
	}
	if scalar("SELECT count(*) FROM users WHERE email_verification_state='legacy' AND email_verified_at IS NULL") != 2 || scalar("SELECT count(*) FROM contacts") != 1 || scalar("SELECT count(*) FROM messages") != 1 || scalar("SELECT count(*) FROM files") != 1 || scalar("SELECT count(*) FROM sessions") != 0 {
		t.Fatal("migration preservation/grandfathering")
	}
	t.Log("MIGRATION_007_008 preserved legacy accounts, contacts, messages and files; sessions excluded by restore")
	caplog := &guardLog{}
	previousLog := log.Writer()
	log.SetOutput(caplog)
	defer log.SetOutput(previousLog)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	policy := filepath.Join(dir, "registration")
	setPolicy := func(open bool) {
		v := "closed\n"
		if open {
			v = "open\n"
		}
		tmp := filepath.Join(dir, "policy-new")
		if os.WriteFile(tmp, []byte(v), 0600) != nil || os.Rename(tmp, policy) != nil {
			t.Fatal("policy fixture")
		}
	}
	setPolicy(false)
	prof := deploymentProfile{origin: "https://dialog-auth.test", host: "dialog-auth.test"}
	f := &guardFakeMail{m: make(chan guardMailFixture, 64)}
	makeServer := func(sender mailSender, accountCap, daily int) *httptest.Server {
		s := &server{db: db, registration: newSignupControl(policy), deployment: prof, cookie: prof.cookieName("18787"), authSlots: make(chan struct{}, 4), dummy: dummyPassword(), authDailyMailCap: daily}
		// No LiveKit configuration, no actual media: initialize only the relevant voice data guards as in the app.
		if s.voiceBoot() != nil {
			t.Fatal("voice state initialization")
		}
		s.startAuthFlows(ctx, sender, accountCap)
		srv := httptest.NewTLSServer(prof.guard("18787", s.routes()))
		t.Cleanup(srv.Close)
		return srv
	}
	one := makeServer(f, 4, 50)
	two := makeServer(f, 4, 50)
	client := func(s *httptest.Server) *http.Client {
		j, _ := cookiejar.New(nil)
		return &http.Client{Transport: s.Client().Transport, Jar: j, Timeout: 15 * time.Second}
	}
	request := func(s *httptest.Server, c *http.Client, path string, data any, origin, ip string) (guardResponse, error) {
		method := "GET"
		var b []byte
		if data != nil {
			method = "POST"
			b, _ = json.Marshal(data)
		}
		req, e := http.NewRequest(method, s.URL+path, bytes.NewReader(b))
		if e != nil {
			return guardResponse{}, e
		}
		req.Host = prof.host
		req.Header.Set("X-Real-IP", ip)
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("Origin", origin)
		if data != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, e := c.Do(req)
		if e != nil {
			return guardResponse{}, e
		}
		defer res.Body.Close()
		out, e := io.ReadAll(io.LimitReader(res.Body, 65536))
		return guardResponse{res.StatusCode, out, res.Cookies(), res.Header.Clone()}, e
	}
	call := func(s *httptest.Server, c *http.Client, path string, data any, want int) guardResponse {
		t.Helper()
		r, e := request(s, c, path, data, prof.origin, "198.51.100.10")
		if e != nil || r.status != want {
			t.Fatalf("%s status=%d expected=%d (transport err=%t)", path, r.status, want, e != nil)
		}
		return r
	}
	post := func(s *httptest.Server, path string, data any, want int) guardResponse {
		return call(s, client(s), path, data, want)
	}
	login := func(s *httptest.Server, c *http.Client, email, password string, want int) guardResponse {
		return call(s, c, "/api/login", map[string]string{"email": email, "password": password}, want)
	}
	register := func(email, username, password string) map[string]string {
		return map[string]string{"email": email, "username": username, "name": "Synthetic QA", "password": password}
	}
	var allTokens []string
	waitMail := func(email string) guardMailFixture {
		t.Helper()
		select {
		case m := <-f.m:
			if m.email != email || len(m.token) != 64 {
				t.Fatal("unexpected fake mail recipient or token format")
			}
			allTokens = append(allTokens, m.token)
			return m
		case <-time.After(8 * time.Second):
			t.Fatal("fake mail timeout")
		}
		return guardMailFixture{}
	}
	// This is private fixture manipulation to exercise expiry/cooldown without waiting 60s or printing tokens.
	cooldown := func() {
		exec("DELETE FROM auth_rate_limits; UPDATE pending_registrations SET last_sent=now()-interval '2 minutes'; UPDATE password_reset_tokens SET last_sent=now()-interval '2 minutes';")
	}
	authData := func(token, password string) map[string]string {
		return map[string]string{"token": token, "password": password}
	}
	noCookie := func(r guardResponse) {
		t.Helper()
		if len(r.cookies) != 0 {
			t.Fatal("unexpected session cookie")
		}
	}
	hashOnly := func(table, email, token string) {
		t.Helper()
		d := sha256.Sum256([]byte(token))
		var n int
		if table == "pending_registrations" {
			n = scalar("SELECT count(*) FROM pending_registrations WHERE email=$1 AND token_digest=$2", email, d[:])
		} else {
			n = scalar("SELECT count(*) FROM password_reset_tokens r JOIN users u ON u.id=r.account WHERE u.email=$1 AND r.token_digest=$2", email, d[:])
		}
		if n != 1 {
			t.Fatal("token digest persistence mismatch")
		}
	}
	// Actual verified HTTP over TLS. Unknown/legacy recovery responses are identical and issue no mail.
	oldClient := client(one)
	lc := login(one, oldClient, "legacy-one@example.invalid", legacy, 200)
	if len(lc.cookies) != 1 || !lc.cookies[0].Secure || !lc.cookies[0].HttpOnly || lc.cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("legacy secure cookie flags")
	}
	call(one, oldClient, "/api/me", nil, 200)
	oldCount := scalar("SELECT count(*) FROM password_reset_tokens")
	a := post(one, "/api/auth/forgot", map[string]string{"email": "legacy-one@example.invalid"}, 202)
	b := post(one, "/api/auth/forgot", map[string]string{"email": "nobody@example.invalid"}, 202)
	if !bytes.Equal(a.body, b.body) || scalar("SELECT count(*) FROM password_reset_tokens") != oldCount {
		t.Fatal("legacy/unknown email enumeration or unverified recovery")
	}
	select {
	case <-f.m:
		t.Fatal("unexpected message for legacy/unknown")
	case <-time.After(120 * time.Millisecond):
	}
	emailA := "verified-a@example.invalid"
	pwdA := token()
	pwdNew := token()
	post(one, "/api/register", register(emailA, "verified_a", pwdA), 403)
	bad, e := request(one, client(one), "/api/auth/forgot", map[string]string{"email": emailA}, "https://other.invalid", "198.51.100.11")
	if e != nil || bad.status != 403 {
		t.Fatal("origin guard")
	}
	setPolicy(true)
	cooldown()
	reg := post(one, "/api/register", register(emailA, "verified_a", pwdA), 202)
	noCookie(reg)
	m := waitMail(emailA)
	hashOnly("pending_registrations", emailA, m.token)
	if scalar("SELECT count(*) FROM pending_registrations WHERE email=$1 AND expires BETWEEN clock_timestamp()+interval '119 minutes' AND clock_timestamp()+interval '121 minutes' AND token_expires BETWEEN clock_timestamp()+interval '29 minutes' AND clock_timestamp()+interval '31 minutes'", emailA) != 1 {
		t.Fatal("pending/verify TTL bounds")
	}
	if bytes.Contains(reg.body, []byte(m.token)) || scalar("SELECT count(*) FROM users WHERE email=$1", emailA) != 0 || scalar("SELECT count(*) FROM pending_registrations WHERE email=$1", emailA) != 1 {
		t.Fatal("pending signup leaked token or created active user")
	}
	login(one, client(one), emailA, pwdA, 401)
	post(one, "/api/auth/verify", authData(m.token, token()), 400)
	exec("UPDATE pending_registrations SET token_expires=now()-interval '1 second' WHERE email=$1", emailA)
	post(one, "/api/auth/verify", authData(m.token, pwdA), 400)
	cooldown()
	noCookie(post(one, "/api/auth/resend", map[string]string{"email": emailA}, 202))
	fresh := waitMail(emailA)
	if fresh.token == m.token {
		t.Fatal("resend token not rotated")
	}
	hashOnly("pending_registrations", emailA, fresh.token)
	post(one, "/api/auth/verify", authData(m.token, pwdA), 400)
	cooldown()
	noCookie(post(one, "/api/auth/verify", authData(fresh.token, pwdA), 200))
	if scalar("SELECT count(*) FROM users WHERE email=$1 AND email_verification_state='verified' AND email_verified_at IS NOT NULL", emailA) != 1 || scalar("SELECT count(*) FROM pending_registrations WHERE email=$1", emailA) != 0 {
		t.Fatal("verify did not activate exactly one account")
	}
	post(one, "/api/auth/verify", authData(fresh.token, pwdA), 400)
	verified1, verified2 := client(one), client(one)
	login(one, verified1, emailA, pwdA, 200)
	login(one, verified2, emailA, pwdA, 200)
	call(one, verified1, "/api/me", nil, 200)
	call(one, verified2, "/api/me", nil, 200)
	t.Log("PENDING_VERIFY_PASS no active user/cookie before email and original password, expired/resend/replay rejected")
	// Configured mail disabled: even a verified address gets generic acknowledgement, no token.
	disabled := makeServer(nil, 4, 50)
	cooldown()
	noCookie(post(disabled, "/api/auth/forgot", map[string]string{"email": emailA}, 202))
	if scalar("SELECT count(*) FROM password_reset_tokens") != 0 {
		t.Fatal("mail disabled produced reset token")
	}
	cooldown()
	ack := post(one, "/api/auth/forgot", map[string]string{"email": emailA}, 202)
	ackUnknown := post(one, "/api/auth/forgot", map[string]string{"email": "other-unknown@example.invalid"}, 202)
	if !bytes.Equal(ack.body, ackUnknown.body) {
		t.Fatal("verified/unknown response enumeration")
	}
	reset := waitMail(emailA)
	hashOnly("password_reset_tokens", emailA, reset.token)
	if scalar("SELECT count(*) FROM password_reset_tokens WHERE expires BETWEEN clock_timestamp()+interval '14 minutes' AND clock_timestamp()+interval '16 minutes'") != 1 {
		t.Fatal("reset TTL bounds")
	}
	exec("UPDATE password_reset_tokens SET expires=now()-interval '1 second' WHERE account=(SELECT id FROM users WHERE email=$1)", emailA)
	post(one, "/api/auth/reset", authData(reset.token, pwdNew), 400)
	cooldown()
	post(one, "/api/auth/forgot", map[string]string{"email": emailA}, 202)
	newReset := waitMail(emailA)
	if newReset.token == reset.token {
		t.Fatal("reset didn't rotate")
	}
	post(one, "/api/auth/reset", authData(reset.token, pwdNew), 400)
	cooldown()
	cleared := post(one, "/api/auth/reset", authData(newReset.token, pwdNew), 200)
	if len(cleared.cookies) != 1 || cleared.cookies[0].MaxAge >= 0 || cleared.cookies[0].Value != "" {
		t.Fatal("reset did not clear cookie only")
	}
	post(one, "/api/auth/reset", authData(newReset.token, pwdNew), 400)
	call(one, verified1, "/api/me", nil, 401)
	call(one, verified2, "/api/me", nil, 401)
	login(one, client(one), emailA, pwdA, 401)
	login(one, client(one), emailA, pwdNew, 200)
	if scalar("SELECT count(*) FROM password_reset_tokens r JOIN users u ON u.id=r.account WHERE u.email=$1", emailA) != 0 {
		t.Fatal("used reset token persisted")
	}
	t.Log("VERIFIED_RESET_PASS generic forgot, disabled fail-closed, expiry/rotation/replay, old password and both old sessions revoked")
	// Cross-instance, same actual DB. Three active users and one final account slot; race for it.
	cooldown()
	racePwd := token()
	var wg sync.WaitGroup
	results := make(chan guardResponse, 6)
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			srv := one
			if i%2 == 1 {
				srv = two
			}
			usr := fmt.Sprintf("race_%d", i)
			r, e := request(srv, client(srv), "/api/register", register(usr+"@example.invalid", usr, racePwd), prof.origin, fmt.Sprintf("198.51.100.%d", 20+i))
			results <- r
			errs <- e
		}(i)
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal("race transport")
		}
	}
	for r := range results {
		if r.status != 202 && r.status != 429 && r.status != 409 {
			t.Fatalf("signup cap race status %d", r.status)
		}
	}
	// Both bounded worker queues commit asynchronously; collect actual admitted
	// fake mails, never infer an account from the generic 202 response.
	var wins []guardMailFixture
	deadline := time.After(5 * time.Second)
collect:
	for {
		select {
		case w := <-f.m:
			if !strings.HasPrefix(w.email, "race_") {
				t.Fatal("wrong race mail")
			}
			wins = append(wins, w)
			allTokens = append(allTokens, w.token)
			if len(wins) == 4 {
				break collect
			}
		case <-deadline:
			break collect
		}
	}
	pendingN := scalar("SELECT count(*) FROM pending_registrations")
	if pendingN < 2 || pendingN > 4 || len(wins) != pendingN || scalar("SELECT count(*) FROM users") != 3 {
		t.Fatal("separate pending cap race")
	}
	setPolicy(false)
	post(two, "/api/auth/verify", authData(wins[0].token, racePwd), 403)
	if scalar("SELECT count(*) FROM users") != 3 {
		t.Fatal("activation while registration closed")
	}
	setPolicy(true)
	cooldown()
	statuses := make(chan int, 2)
	for i, srv := range []*httptest.Server{one, two} {
		wg.Add(1)
		go func(i int, srv *httptest.Server) {
			defer wg.Done()
			r, e := request(srv, client(srv), "/api/auth/verify", authData(wins[i].token, racePwd), prof.origin, "198.51.100.50")
			if e != nil {
				statuses <- 0
			} else {
				statuses <- r.status
			}
		}(i, srv)
	}
	wg.Wait()
	close(statuses)
	n200 := 0
	for st := range statuses {
		if st == 200 {
			n200++
		} else if st != 400 && st != 403 && st != 409 && st != 429 {
			t.Fatalf("verify race status %d", st)
		}
	}
	if n200 != 1 || scalar("SELECT count(*) FROM users") != 4 || scalar("SELECT count(*) FROM pending_registrations") != pendingN-1 {
		t.Fatal("concurrent activation created wrong count")
	}
	// Replay both contenders; winner was consumed, loser is blocked by active cap.
	for _, w := range wins[:2] {
		r, e := request(one, client(one), "/api/auth/verify", authData(w.token, racePwd), prof.origin, "198.51.100.51")
		if e != nil || r.status != 400 && r.status != 403 {
			t.Fatal("post-cap replay")
		}
	}
	// Fixture-only cleanup of unused pending contenders before snapshot test.
	exec("DELETE FROM pending_registrations WHERE email LIKE 'race_%@example.invalid'")
	t.Log("REGISTRATION_CLOSE_AND_ACCOUNT_CAP_RACE_PASS two independent handler instances, one database, exact active-account cap")
	// Restarted/new handler with a smaller daily budget cannot bypass durable mail admissions.
	daily := makeServer(f, 6, 1)
	cooldown()
	before := scalar("SELECT count(*) FROM auth_mail_attempts")
	noCookie(post(daily, "/api/auth/forgot", map[string]string{"email": emailA}, 202))
	select {
	case <-f.m:
		t.Fatal("mail exceeded durable cap")
	case <-time.After(350 * time.Millisecond):
	}
	if scalar("SELECT count(*) FROM auth_mail_attempts") != before || scalar("SELECT count(*) FROM password_reset_tokens") != 0 {
		t.Fatal("durable mail cap bypass")
	}
	t.Log("DURABLE_DAILY_MAIL_CAP_PASS")
	// Leave a pending registration, reset and genuine session for schema008 backup exclusion tests.
	more := makeServer(f, 7, 50)
	cooldown()
	emailPending := "snapshotpending@example.invalid"
	pendingPwd := token()
	post(more, "/api/register", register(emailPending, "snapshot_pending", pendingPwd), 202)
	pending := waitMail(emailPending)
	hashOnly("pending_registrations", emailPending, pending.token)
	cooldown()
	post(more, "/api/auth/forgot", map[string]string{"email": emailA}, 202)
	outstanding := waitMail(emailA)
	hashOnly("password_reset_tokens", emailA, outstanding.token)
	if scalar("SELECT count(*) FROM pending_registrations") != 1 || scalar("SELECT count(*) FROM password_reset_tokens") != 1 || scalar("SELECT count(*) FROM sessions") < 1 {
		t.Fatal("schema8 snapshot does not contain bearer test rows")
	}
	for _, secret := range append(allTokens, legacy, pwdA, pwdNew, racePwd, pendingPwd) {
		if strings.Contains(caplog.text(), secret) {
			t.Fatal("raw secret logged")
		}
	}
	t.Log("AUTH_TOKEN_LOG_AND_DIGEST_PASS fake-only delivery, no raw secret in captured backend logs; snapshot has live bearer fixtures")
}
