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
	if migrate(db) != nil || scalar("SELECT max(version) FROM dialog_migrations") != 9 {
		t.Fatal("schema007 to009 migration failed")
	}
	if scalar("SELECT count(*) FROM users WHERE email_verification_state='legacy' AND email_verified_at IS NULL") != 2 || scalar("SELECT count(*) FROM contacts") != 1 || scalar("SELECT count(*) FROM messages") != 1 || scalar("SELECT count(*) FROM files") != 1 || scalar("SELECT count(*) FROM sessions") != 0 {
		t.Fatal("migration preservation/grandfathering")
	}
	t.Log("MIGRATION_007_009 preserved legacy accounts, contacts, messages and files; sessions excluded by restore")
	if scalar("SELECT admitted FROM public_beta_seats WHERE singleton") != 0 || scalar("SELECT seat_limit FROM public_beta_seats WHERE singleton") != 50 {
		t.Fatal("existing users must not consume any initial beta seats")
	}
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
		s := &server{db: db, registration: newSignupControl(policy), deployment: prof, cookie: prof.cookieName("18787"), authSlots: make(chan struct{}, 4), dummy: dummyPassword(), authQuota: &authMailQuota{daily, 100, 20}}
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
	// New PUBLIC quota is independent of the existing absolute all-accounts cap.
	// Seed 47 representative prior admitted users only in this ephemeral fixture,
	// then run both final candidates over HTTPS against separate server instances.
	if n := scalar("SELECT admitted FROM public_beta_seats WHERE singleton"); n != 2 {
		t.Fatalf("expected 2 public activations; got %d", n)
	}
	exec(`BEGIN; INSERT INTO users(name,username,email,password_hash,email_verification_state,email_verified_at)
 SELECT 'Seed', 'beta_seed_'||i, 'beta-seed-'||i||'@example.invalid', decode(repeat('00',60),'hex'), 'verified',clock_timestamp() FROM generate_series(1,47) i;
 UPDATE public_beta_seats SET admitted=49 WHERE singleton;COMMIT;`)
	capA, capB := makeServer(f, 1000, 1000), makeServer(f, 1000, 1000)
	cooldown()
	betaPw := token()
	var pendingWins []guardMailFixture
	for _, u := range []string{"seatone", "seattwo"} {
		email := u + "@example.invalid"
		post(capA, "/api/register", register(email, u, betaPw), 202)
		msg := waitMail(email)
		pendingWins = append(pendingWins, msg)
		allTokens = append(allTokens, msg.token)
	}
	state := func(srv *httptest.Server) string {
		resp := call(srv, client(srv), "/api/registration-status", nil, 200)
		var st struct{ State string }
		if json.Unmarshal(resp.body, &st) != nil {
			t.Fatal("missing global registration state")
		}
		return st.State
	}
	if state(capA) != "open" || state(capB) != "open" {
		t.Fatal("pending did not reserve the last seat")
	}
	cooldown()
	beforeUsers := scalar("SELECT count(*) FROM users")
	type seatResult struct{ idx, code int }
	returns := make(chan seatResult, 2)
	for i, srv := range []*httptest.Server{capA, capB} {
		go func(i int, h *httptest.Server) {
			resp, err := request(h, client(h), "/api/auth/verify", authData(pendingWins[i].token, betaPw), prof.origin, "198.51.100.58")
			if err != nil {
				returns <- seatResult{i, 0}
			} else {
				returns <- seatResult{i, resp.status}
			}
		}(i, srv)
	}
	winner, loser := -1, -1
	for range 2 {
		v := <-returns
		switch v.code {
		case 200:
			winner = v.idx
		case 409:
			loser = v.idx
		default:
			t.Fatalf("unexpected final-seat result %d", v.code)
		}
	}
	if winner < 0 || loser < 0 || scalar("SELECT admitted FROM public_beta_seats") != 50 || scalar("SELECT count(*) FROM users") != beforeUsers+1 || state(capA) != "full" {
		t.Fatal("last seat not atomically admitted")
	}
	post(capA, "/api/auth/verify", authData(pendingWins[winner].token, betaPw), 409)
	post(capB, "/api/auth/resend", map[string]string{"email": "nobody@example.invalid"}, 409)
	sameA := post(capA, "/api/register", register("verified-a@example.invalid", "verified_a", betaPw), 409)
	sameB := post(capA, "/api/register", register("nonexistent@example.invalid", "seatnew", betaPw), 409)
	if !bytes.Equal(sameA.body, sameB.body) {
		t.Fatal("availability must be account independent")
	}
	// No automatic re-opening on raising limit; explicit operator authorization
	// and open file are BOTH required. Lower limit doesn't delete/log anyone out.
	exec("UPDATE public_beta_seats SET seat_limit=49,exhausted=exhausted OR admitted>=49 WHERE singleton")
	if state(capB) != "full" {
		t.Fatal("lowered limit")
	}
	exec("UPDATE public_beta_seats SET seat_limit=51,exhausted=exhausted OR admitted>=51 WHERE singleton")
	if state(capB) != "full" {
		t.Fatal("limit changes must not reopen an exhausted beta")
	}
	setPolicy(false)
	exec("UPDATE public_beta_seats SET exhausted=false WHERE singleton AND admitted<seat_limit")
	if state(capB) != "closed" {
		t.Fatal("manual closed gate lost")
	}
	setPolicy(true)
	if state(capA) != "open" {
		t.Fatal("authorized live quota raise not visible")
	}
	cooldown()
	post(capB, "/api/auth/verify", authData(pendingWins[loser].token, betaPw), 200)
	if scalar("SELECT admitted FROM public_beta_seats") != 51 || state(capB) != "full" {
		t.Fatal("second limit")
	}
	// Return this synthetic database to its prior fixture for the existing
	// password-reset and snapshot assertions. No deployed data is touched.
	setPolicy(false)
	exec("DELETE FROM users WHERE username LIKE 'beta_seed_%' OR username IN ('seatone','seattwo'); UPDATE public_beta_seats SET seat_limit=50,admitted=2,exhausted=false WHERE singleton")
	setPolicy(true)
	t.Log("FIRST50_49_TO_50_HTTPS_RACE_PASS 2 HTTPS instances, 1 active DB, 2 contenders: 200/409, state=full; existing accounts excluded; replay/resend/full and dynamic limit/latch 50->49->51 PASS")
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

	// 31-day budget from the same real PG ledger. Seed older synthetic reservations
	// (not real SMTP sends); daily cap alone would permit all new attempts.
	cooldown()
	quotaEmail := "monthlypending@example.invalid"
	quotaPwd := token()
	post(capA, "/api/register", register(quotaEmail, "monthlypending", quotaPwd), 202)
	quotaMessage := waitMail(quotaEmail)
	exec("INSERT INTO auth_mail_attempts(attempted_at,claimed,purpose) SELECT clock_timestamp()-interval '30 days',true,'verify' FROM generate_series(1,79-(SELECT count(*)::int FROM auth_mail_attempts WHERE purpose='verify'))")
	if scalar("SELECT count(*) FROM auth_mail_attempts WHERE purpose='verify'") != 79 || state(capA) != "open" {
		t.Fatal("quota fixture or premature pause")
	}
	// Independent database transactions race for the final mail reservations.
	reserveRace := func(purpose string) int64 {
		t.Helper()
		type result struct {
			id  int64
			err error
		}
		done := make(chan result, 2)
		for range 2 {
			go func() {
				c, cancel := context.WithTimeout(ctx, 4*time.Second)
				defer cancel()
				tx, e := db.BeginTx(c, nil)
				if e != nil {
					done <- result{0, e}
					return
				}
				defer tx.Rollback()
				id, e := reserveAuthMailTx(c, tx, authMailQuota{50, 100, 20}, purpose)
				if e == nil {
					e = tx.Commit()
				}
				done <- result{id, e}
			}()
		}
		var granted int64
		for range 2 {
			r := <-done
			if r.err != nil {
				t.Fatal("concurrent quota reservation failed")
			}
			if r.id != 0 {
				if granted != 0 {
					t.Fatal("quota over-admitted")
				}
				granted = r.id
			}
		}
		if granted == 0 {
			t.Fatal("no winner at available quota")
		}
		return granted
	}
	lastVerify := reserveRace("verify")
	if state(capA) != "paused" || state(capB) != "paused" || scalar("SELECT count(*) FROM auth_mail_attempts WHERE purpose='verify'") != 80 {
		t.Fatal("verify pool not atomically capped")
	}
	cooldown()
	a = post(capA, "/api/register", register(emailA, "verified_a", quotaPwd), 423)
	b = post(capB, "/api/register", register("nobody@example.invalid", "absentmonthly", quotaPwd), 423)
	if !bytes.Equal(a.body, b.body) {
		t.Fatal("paused registration account oracle")
	}
	post(capA, "/api/auth/resend", map[string]string{"email": quotaEmail}, 423)
	hashOnly("pending_registrations", quotaEmail, quotaMessage.token)
	// Paused intake must not invalidate an already-issued valid link.
	cooldown()
	post(capB, "/api/auth/verify", authData(quotaMessage.token, quotaPwd), 200)
	login(capA, client(capA), quotaEmail, quotaPwd, 200)
	// The monthly reserved pool is still available for real reset issuance.
	cooldown()
	post(capA, "/api/auth/forgot", map[string]string{"email": emailA}, 202)
	quotaReset := waitMail(emailA)
	hashOnly("password_reset_tokens", emailA, quotaReset.token)
	// Fill the remaining total pool with old fail-conservative reset reservations,
	// then race two independent transactions for the 100th attempt.
	exec("INSERT INTO auth_mail_attempts(attempted_at,claimed,purpose) SELECT clock_timestamp()-interval '30 days',true,'reset' FROM generate_series(1,99-(SELECT count(*)::int FROM auth_mail_attempts))")
	if scalar("SELECT count(*) FROM auth_mail_attempts") != 99 {
		t.Fatal("quota total fixture")
	}
	lastReset := reserveRace("reset")
	if scalar("SELECT count(*) FROM auth_mail_attempts") != 100 {
		t.Fatal("total mail limit")
	}
	cooldown()
	a = post(capA, "/api/auth/forgot", map[string]string{"email": emailA}, 202)
	b = post(capB, "/api/auth/forgot", map[string]string{"email": "nobody@example.invalid"}, 202)
	if !bytes.Equal(a.body, b.body) {
		t.Fatal("full mail reset account oracle")
	}
	select {
	case <-f.m:
		t.Fatal("sent mail beyond monthly hard total")
	case <-time.After(350 * time.Millisecond):
	}
	hashOnly("password_reset_tokens", emailA, quotaReset.token)
	post(capB, "/api/auth/reset", authData(quotaReset.token, pwdNew), 200)
	// At an active-seat latch, rolling capacity reappearing must NOT reopen intake.
	exec("UPDATE public_beta_seats SET exhausted=true")
	exec("UPDATE auth_mail_attempts SET attempted_at=clock_timestamp()-interval '745 hours' WHERE attempted_at<clock_timestamp()-interval '29 days'")
	remaining, e := mailQuotaRoom(ctx, db, authMailQuota{50, 100, 20}, "verify")
	if e != nil || !remaining || state(capA) != "full" {
		t.Fatal("rolling aging rearmed spent seat latch")
	}
	dead, deadCancel := context.WithCancel(ctx)
	deadCancel()
	if allow, e := mailQuotaRoom(dead, db, authMailQuota{50, 100, 20}, "verify"); e == nil || allow {
		t.Fatal("unavailable ledger must fail closed")
	}
	if allow, e := mailQuotaRoom(ctx, db, authMailQuota{50, 0, 0}, "reset"); e != nil || allow {
		t.Fatal("zero cap must deny reset sends")
	}
	// Remove only synthetic race/aged fixtures, preserve genuine mail reservations,
	// and restore fixture seat state for pre-existing snapshot tests.
	setPolicy(false)
	exec("DELETE FROM auth_mail_attempts WHERE attempted_at<clock_timestamp()-interval '29 days' OR id IN ($1,$2)", lastVerify, lastReset)
	exec("DELETE FROM users WHERE email=$1", quotaEmail)
	exec("UPDATE public_beta_seats SET exhausted=false,admitted=2")
	setPolicy(true)
	t.Log("MONTHLY_MAIL_31D_79_TO_80_99_TO_100_RACE_PASS paused for verify/resend, reserved reset working, existing token still valid, no enumeration, expiry and fail-closed, spent-seat latch unchanged")

	// Leave a pending registration, reset and genuine session for schema009 backup exclusion tests.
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
		t.Fatal("schema9 snapshot does not contain bearer test rows")
	}
	for _, secret := range append(allTokens, legacy, pwdA, pwdNew, racePwd, pendingPwd) {
		if strings.Contains(caplog.text(), secret) {
			t.Fatal("raw secret logged")
		}
	}
	t.Log("AUTH_TOKEN_LOG_AND_DIGEST_PASS fake-only delivery, no raw secret in captured backend logs; snapshot has live bearer fixtures")
}

// Explicit preexisting VERIFIED-account case; the runner supplies an isolated
// restored schema8 snapshot with two old accounts, a contact, DM and file.
func TestFirst50SchemaEight(t *testing.T) {
	dsn := os.Getenv("DIALOG_EIGHT_BASELINE_DSN")
	if dsn == "" {
		t.Skip("requires disposable schema8 fixture")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Hostname() != "127.0.0.1" || u.Path != "/eight_baseline" {
		t.Fatal("wrong fixture")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	count := func(q string) int {
		var i int
		if db.QueryRow(q).Scan(&i) != nil {
			t.Fatal("fixture query")
		}
		return i
	}
	if count("SELECT max(version) FROM dialog_migrations") != 8 || count("SELECT count(*) FROM users WHERE email_verification_state='verified'") != 1 {
		t.Fatal("baseline")
	}
	if migrate(db) != nil || migrate(db) != nil {
		t.Fatal("migration or restart")
	}
	if count("SELECT count(*) FROM auth_mail_attempts WHERE purpose='verify'") != 1 {
		t.Fatal("historical mail not charged to verify pool")
	}
	if count("SELECT admitted FROM public_beta_seats") != 0 || count("SELECT seat_limit FROM public_beta_seats") != 50 || count("SELECT count(*) FROM users WHERE email_verification_state='verified'") != 1 || count("SELECT count(*) FROM users WHERE email_verification_state='legacy'") != 1 || count("SELECT count(*) FROM messages") != 1 || count("SELECT count(*) FROM files") != 1 || count("SELECT count(*) FROM contacts") != 1 {
		t.Fatal("data/seat invariants")
	}
	t.Log("SCHEMA8_TO_9_PASS existing verified and legacy users untouched, 0 of 50 seats used, restart idempotent")
}
