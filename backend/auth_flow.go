package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	authAdmissionLock       int64 = 34172931
	authRateLock            int64 = 34172932
	authMailLock            int64 = 34172933
	authDefaultAccountCap         = 1000
	authDefaultMailDailyCap       = 50
	authRateRowCap                = 8192
	authQueueSize                 = 32
)

type authIssue struct {
	kind, email, username, name string
	hash                        []byte
	queuedAt                    time.Time
}
type authDelivery struct {
	kind, email, token string
	reservation        int64
}
type authState struct {
	sender                               mailSender
	requests                             chan authIssue
	deliveries                           chan authDelivery
	deliverySlots                        chan struct{}
	accountCap, pendingCap, mailDailyCap int
}

func boundedAuthEnv(name string, fallback, max int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	n, e := strconv.Atoi(raw)
	if e != nil || n < 1 || n > max || strconv.Itoa(n) != raw {
		return 0, errors.New("invalid auth limit configuration: " + name)
	}
	return n, nil
}
func authAccountCapFromEnv() (int, error) {
	return boundedAuthEnv("DIALOG_AUTH_ACCOUNT_CAP", authDefaultAccountCap, 100000)
}
func authMailCapFromEnv() (int, error) {
	return boundedAuthEnv("DIALOG_AUTH_MAIL_DAILY_CAP", authDefaultMailDailyCap, 1000)
}

// Separate bounded database and transport queues: no HTTP response waits on
// account lookup or SMTP, and no raw token is persisted.
func (s *server) startAuthFlows(ctx context.Context, sender mailSender, accountCap int) {
	if accountCap < 1 || accountCap > 100000 {
		panic("invalid auth account cap")
	}
	daily := s.authDailyMailCap
	if daily == 0 {
		daily = authDefaultMailDailyCap
	}
	f := &authState{sender: sender, accountCap: accountCap, pendingCap: min(512, accountCap), mailDailyCap: daily, requests: make(chan authIssue, authQueueSize), deliveries: make(chan authDelivery, authQueueSize), deliverySlots: make(chan struct{}, authQueueSize)}
	s.authFlow = f
	s.authRateSlots = make(chan struct{}, 3)
	for i := 0; i < 2; i++ {
		go s.authIssueWorker(ctx, f)
	}
	go s.authDeliveryWorker(ctx, f)
	go s.authJanitor(ctx)
}
func (s *server) authJanitor(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c, cancel := context.WithTimeout(ctx, 10*time.Second)
			for _, q := range []string{"DELETE FROM pending_registrations WHERE expires<=clock_timestamp()", "DELETE FROM password_reset_tokens WHERE expires<=clock_timestamp()", "DELETE FROM auth_rate_limits WHERE expires<=clock_timestamp()", "DELETE FROM auth_mail_attempts WHERE attempted_at<=clock_timestamp()-interval '24 hours'"} {
				if _, e := s.db.ExecContext(c, q); e != nil && c.Err() == nil {
					log.Print("auth expiry cleanup pending")
				}
			}
			cancel()
		}
	}
}
func makeMailToken() (string, [32]byte, error) {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", [32]byte{}, e
	}
	raw := hex.EncodeToString(b[:])
	return raw, sha256.Sum256([]byte(raw)), nil
}
func mailTokenDigest(raw string) ([32]byte, bool) {
	if len(raw) != 64 {
		return [32]byte{}, false
	}
	for _, c := range raw {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return [32]byte{}, false
		}
	}
	return sha256.Sum256([]byte(raw)), true
}
func authEmail(raw string) string {
	e := strings.ToLower(strings.TrimSpace(raw))
	if !authMailAddress(e) {
		return ""
	}
	return e
}
func validAuthPassword(p string) bool {
	return utf8.ValidString(p) && utf8.RuneCountInString(p) >= 8 && len(p) <= 72 && strings.TrimSpace(p) != ""
}
func acceptedAuth(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	send(w, ok)
}
func badAuthLink(w http.ResponseWriter) {
	fail(w, 400, "Ссылка недействительна или срок её действия истёк")
}
func authUnavailable(w http.ResponseWriter) {
	fail(w, 503, "Сервис почты временно недоступен")
}
func cleanAuthError(w http.ResponseWriter, e error) bool {
	if e == nil {
		return true
	}
	log.Print("authentication storage operation failed")
	fail(w, 500, "Не удалось выполнить операцию")
	return false
}
func (s *server) limitAuthWork(w http.ResponseWriter) bool {
	select {
	case s.authSlots <- struct{}{}:
		return true
	default:
		authTooMany(w)
		return false
	}
}

// Durable scope-separated hash keys; database time controls windows. Global
// quota is consumed even when a narrower bucket denies; cardinality hard-capped.
type rateRule struct {
	scope          string
	key            [32]byte
	seconds, limit int
}

func authKey(scope, value string) [32]byte { return sha256.Sum256([]byte(scope + "\x00" + value)) }
func rateRuleKey(scope, value string, seconds, limit int) rateRule {
	return rateRule{scope, authKey(scope, value), seconds, limit}
}
func (s *server) rateAllow(ctx context.Context, rules []rateRule, stamp ...*time.Time) (bool, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	if len(stamp) == 1 && stamp[0] != nil {
		if e = tx.QueryRowContext(ctx, "SELECT transaction_timestamp()").Scan(stamp[0]); e != nil {
			return false, e
		}
	}
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", authRateLock); e != nil {
		return false, e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM auth_rate_limits WHERE expires<=clock_timestamp()"); e != nil {
		return false, e
	}
	var n int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM auth_rate_limits").Scan(&n); e != nil {
		return false, e
	}
	if n+len(rules) > authRateRowCap {
		return false, tx.Commit()
	}
	for _, r := range rules {
		var used int
		e = tx.QueryRowContext(ctx, `
   INSERT INTO auth_rate_limits(scope,key_digest,expires,used) VALUES($1,$2,clock_timestamp()+make_interval(secs=>$3),1)
   ON CONFLICT(scope,key_digest) DO UPDATE SET
   expires=CASE WHEN auth_rate_limits.expires<=clock_timestamp() THEN excluded.expires ELSE auth_rate_limits.expires END,
   used=CASE WHEN auth_rate_limits.expires<=clock_timestamp() THEN 1 ELSE auth_rate_limits.used+1 END
   WHERE auth_rate_limits.expires<=clock_timestamp() OR auth_rate_limits.used<$4 RETURNING used`, r.scope, r.key[:], r.seconds, r.limit).Scan(&used)
		if errors.Is(e, sql.ErrNoRows) {
			return false, tx.Commit()
		}
		if e != nil {
			return false, e
		}
	}
	return true, tx.Commit()
}
func (s *server) authRate(w http.ResponseWriter, r *http.Request, kind, email, username string, digest *[32]byte, stamp ...*time.Time) bool {
	// Bound waiting for the global DB admission lock in the real service.
	if s.authRateSlots != nil {
		select {
		case s.authRateSlots <- struct{}{}:
			defer func() { <-s.authRateSlots }()
		default:
			authTooMany(w)
			return false
		}
	}
	ip := r.Header.Get("X-Real-IP")
	if !s.deployment.public() {
		ip, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	key, valid := clientIPKey(ip)
	if !valid {
		authTooMany(w)
		return false
	}
	var rules []rateRule
	switch kind {
	case "register", "resend", "forgot":
		rules = []rateRule{rateRuleKey("mail-global", "", 60, 12), rateRuleKey("mail-global-hour", "", 3600, 80), {scope: "mail-ip", key: key, seconds: 60, limit: 4}}
		rules = append(rules, rateRuleKey("mail-email-cool", email, 60, 1), rateRuleKey("mail-email-hour", email, 3600, 4))
		if username != "" {
			rules = append(rules, rateRuleKey("register-handle", username, 3600, 4))
		}
	case "login":
		rules = []rateRule{rateRuleKey("login-global", "", 60, 60), {scope: "login-ip", key: key, seconds: 60, limit: 20}, rateRuleKey("login-email", email, 60, 8)}
	case "change":
		rules = []rateRule{rateRuleKey("change-global", "", 60, 60), {scope: "change-ip", key: key, seconds: 60, limit: 12}, rateRuleKey("change-account", email, 60, 6)}
	case "verify", "reset":
		rules = []rateRule{rateRuleKey(kind+"-global", "", 60, 60), {scope: kind + "-ip", key: key, seconds: 60, limit: 12}}
		if digest != nil {
			rules = append(rules, rateRule{scope: kind + "-token", key: *digest, seconds: 900, limit: 6})
		}
	default:
		fail(w, 400, "Некорректные данные")
		return false
	}
	rateCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	allow, e := s.rateAllow(rateCtx, rules, stamp...)
	if rateCtx.Err() != nil {
		authTooMany(w)
		return false
	}
	if !cleanAuthError(w, e) {
		return false
	}
	if !allow {
		authTooMany(w)
	}
	return allow
}
func (s *server) enqueueAuth(w http.ResponseWriter, j authIssue) {
	if j.queuedAt.IsZero() {
		j.queuedAt = time.Now()
	}
	if s.authFlow == nil || s.authFlow.sender == nil {
		if j.kind == "register" {
			authUnavailable(w)
		} else {
			acceptedAuth(w)
		}
		return
	}
	// Queue acceptance is independent of account existence.
	select {
	case s.authFlow.requests <- j:
		acceptedAuth(w)
	default:
		authTooMany(w)
	}
}
func (s *server) register(w http.ResponseWriter, r *http.Request) {
	if !s.registration.open() {
		registrationClosed(w)
		return
	}
	var in accountInput
	if !parse(w, r, &in) {
		return
	}
	u := user{Name: in.Name, Username: in.Username, Email: authEmail(in.Email)}
	if u.Email == "" {
		fail(w, 400, "Проверьте адрес почты")
		return
	}
	if !validAuthPassword(in.Password) {
		fail(w, 400, "Пароль: от 8 символов до 72 байт")
		return
	}
	if !validProfile(w, &u) {
		return
	}
	if s.authFlow == nil || s.authFlow.sender == nil {
		authUnavailable(w)
		return
	}
	if !s.authRate(w, r, "register", u.Email, u.Username, nil) || !s.limitAuthWork(w) {
		return
	}
	defer func() { <-s.authSlots }()
	hash, e := bcrypt.GenerateFromPassword([]byte(in.Password), cost)
	if !cleanAuthError(w, e) {
		return
	}
	if !s.registration.open() {
		registrationClosed(w)
		return
	}
	s.enqueueAuth(w, authIssue{kind: "register", email: u.Email, name: u.Name, username: u.Username, hash: hash})
}
func (s *server) authAddressRequest(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var queuedAt time.Time
		if kind == "resend" && !s.registration.open() {
			registrationClosed(w)
			return
		}
		var in struct{ Email string }
		if !parse(w, r, &in) {
			return
		}
		email := authEmail(in.Email)
		if email == "" {
			fail(w, 400, "Проверьте адрес почты")
			return
		}
		if !s.authRate(w, r, kind, email, "", nil, &queuedAt) {
			return
		}
		s.enqueueAuth(w, authIssue{kind: kind, email: email, queuedAt: queuedAt})
	}
}
func (s *server) authIssueWorker(ctx context.Context, f *authState) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-f.requests:
			// Reserve bounded memory BEFORE a token can be issued/replaced.
			select {
			case f.deliverySlots <- struct{}{}:
			default:
				log.Print("authentication delivery capacity reached")
				continue
			}
			c, cancel := context.WithTimeout(ctx, 8*time.Second)
			d, e := s.issueAuthToken(c, f, j)
			cancel()
			if e != nil {
				log.Print("authentication request not completed")
			}
			if d.token == "" {
				<-f.deliverySlots
				continue
			}
			select {
			case f.deliveries <- d:
			case <-ctx.Done():
				<-f.deliverySlots
				return
			}
		}
	}
}
func (s *server) authDeliveryWorker(ctx context.Context, f *authState) {
	for {
		select {
		case <-ctx.Done():
			return
		case d := <-f.deliveries:
			s.deliverAuthMail(ctx, f, d)
			<-f.deliverySlots
		}
	}
}
func (s *server) deliverAuthMail(ctx context.Context, f *authState, d authDelivery) {
	if f.sender == nil || d.kind == "verify" && !s.registration.open() {
		return
	}
	c, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	digest, valid := mailTokenDigest(d.token)
	if !valid {
		return
	}
	var current bool
	var q string
	if d.kind == "verify" {
		q = "SELECT EXISTS(SELECT 1 FROM pending_registrations WHERE email=$1 AND token_digest=$2 AND token_expires>clock_timestamp() AND expires>clock_timestamp())"
	}
	if d.kind == "reset" {
		q = "SELECT EXISTS(SELECT 1 FROM password_reset_tokens p JOIN users u ON u.id=p.account WHERE u.email=$1 AND u.email_verification_state='verified' AND p.token_digest=$2 AND p.expires>clock_timestamp())"
	}
	if q == "" || s.db.QueryRowContext(c, q, d.email, digest[:]).Scan(&current) != nil || !current {
		return
	}
	// Atomically consume the earlier reservation and extend its 24-hour time
	// from the actual SMTP attempt. Shutdown/obsolete links consume reservations
	// conservatively; no resend can rotate a token at exhausted quota.
	tx, e := s.db.BeginTx(c, nil)
	if e != nil {
		return
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(c, "SELECT pg_advisory_xact_lock($1)", authMailLock); e != nil {
		return
	}
	var one int
	if e = tx.QueryRowContext(c, "UPDATE auth_mail_attempts SET claimed=true,attempted_at=clock_timestamp() WHERE id=$1 AND NOT claimed AND attempted_at>clock_timestamp()-interval '24 hours' RETURNING 1", d.reservation).Scan(&one); e != nil {
		return
	}
	if e = tx.Commit(); e != nil {
		return
	}
	// Recheck after waiting for the quota transaction, immediately before
	// dispatch. No DB lock is held during SMTP.
	if s.db.QueryRowContext(c, q, d.email, digest[:]).Scan(&current) != nil || !current || d.kind == "verify" && !s.registration.open() {
		return
	}
	if e = f.sender.Send(c, d.kind, d.email, d.token); e != nil {
		log.Print("authentication delivery unavailable")
	}
}

// Called in the same transaction as issuing/replacing the token. If daily
// quota is exhausted the caller rolls back, retaining any still-valid link.
func reserveAuthMailTx(ctx context.Context, tx *sql.Tx, cap int) (int64, error) {
	if cap < 1 || cap > 1000 {
		return 0, errors.New("invalid mail cap")
	}
	if _, e := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", authMailLock); e != nil {
		return 0, e
	}
	if _, e := tx.ExecContext(ctx, "DELETE FROM auth_mail_attempts WHERE attempted_at<=clock_timestamp()-interval '24 hours'"); e != nil {
		return 0, e
	}
	var n int
	if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM auth_mail_attempts").Scan(&n); e != nil {
		return 0, e
	}
	if n >= cap {
		return 0, nil
	}
	var id int64
	e := tx.QueryRowContext(ctx, "INSERT INTO auth_mail_attempts DEFAULT VALUES RETURNING id").Scan(&id)
	return id, e
}
func (s *server) reserveAuthMail(ctx context.Context, cap int) (bool, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	id, e := reserveAuthMailTx(ctx, tx, cap)
	if e != nil {
		return false, e
	}
	return id != 0, tx.Commit()
}
func (s *server) issueAuthToken(ctx context.Context, f *authState, j authIssue) (authDelivery, error) {
	var none authDelivery
	if f.sender == nil {
		return none, nil
	}
	raw, digest, e := makeMailToken()
	if e != nil {
		return none, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return none, e
	}
	defer tx.Rollback()
	if j.kind == "forgot" {
		// Lock account BEFORE token row, matching reset and change-password.
		var uid int64
		var changed time.Time
		e = tx.QueryRowContext(ctx, "SELECT id,password_changed_at FROM users WHERE email=$1 AND email_verification_state='verified' FOR UPDATE", j.email).Scan(&uid, &changed)
		if errors.Is(e, sql.ErrNoRows) {
			return none, nil
		}
		if e != nil {
			return none, e
		}
		if changed.After(j.queuedAt) {
			return none, nil
		}
		var n int
		e = tx.QueryRowContext(ctx, `
  INSERT INTO password_reset_tokens(account,token_digest,expires,last_sent) VALUES($1,$2,clock_timestamp()+interval '15 minutes',clock_timestamp())
  ON CONFLICT(account) DO UPDATE SET token_digest=excluded.token_digest,expires=excluded.expires,last_sent=excluded.last_sent
  WHERE password_reset_tokens.last_sent<=clock_timestamp()-interval '60 seconds' RETURNING 1`, uid, digest[:]).Scan(&n)
		if errors.Is(e, sql.ErrNoRows) {
			return none, nil
		}
		if e != nil {
			return none, e
		}
		reservation, e := reserveAuthMailTx(ctx, tx, f.mailDailyCap)
		if e != nil || reservation == 0 {
			return none, e
		}
		if e = tx.Commit(); e != nil {
			return none, e
		}
		return authDelivery{"reset", j.email, raw, reservation}, nil
	}
	if j.kind != "register" && j.kind != "resend" {
		return none, errors.New("invalid auth job")
	}
	if !s.registration.open() {
		return none, nil
	}
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", authAdmissionLock); e != nil {
		return none, e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM pending_registrations WHERE expires<=clock_timestamp()"); e != nil {
		return none, e
	}
	var count int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count); e != nil {
		return none, e
	}
	if count >= f.accountCap {
		return none, nil
	}
	if j.kind == "register" {
		// Duplicate initiation never alters pending credentials or rotates token.
		var n int
		e = tx.QueryRowContext(ctx, `
  INSERT INTO pending_registrations(email,username,name,password_hash,token_digest,token_expires,expires,last_sent)
  SELECT $1,$2,$3,$4,$5,clock_timestamp()+interval '30 minutes',clock_timestamp()+interval '2 hours',clock_timestamp()
  WHERE NOT EXISTS(SELECT 1 FROM users WHERE email=$1 OR username=$2)
  AND (SELECT count(*) FROM pending_registrations)<$6
  ON CONFLICT DO NOTHING RETURNING 1`, j.email, j.username, j.name, j.hash, digest[:], f.pendingCap).Scan(&n)
		if errors.Is(e, sql.ErrNoRows) {
			return none, nil
		}
		if e != nil {
			return none, e
		}
	} else {
		var n int
		e = tx.QueryRowContext(ctx, `
  UPDATE pending_registrations SET token_digest=$2,token_expires=least(expires,clock_timestamp()+interval '30 minutes'),last_sent=clock_timestamp()
  WHERE email=$1 AND expires>clock_timestamp() AND last_sent<=clock_timestamp()-interval '60 seconds'
  AND NOT EXISTS(SELECT 1 FROM users WHERE users.email=$1 OR users.username=pending_registrations.username)
  RETURNING 1`, j.email, digest[:]).Scan(&n)
		if errors.Is(e, sql.ErrNoRows) {
			return none, nil
		}
		if e != nil {
			return none, e
		}
	}
	reservation, e := reserveAuthMailTx(ctx, tx, f.mailDailyCap)
	if e != nil || reservation == 0 {
		return none, e
	}
	if !s.registration.open() {
		return none, nil
	}
	if e = tx.Commit(); e != nil {
		return none, e
	}
	return authDelivery{"verify", j.email, raw, reservation}, nil
}

type mailLinkInput struct{ Token, Password string }

func (s *server) verifyEmail(w http.ResponseWriter, r *http.Request) {
	if !s.registration.open() {
		registrationClosed(w)
		return
	}
	var in mailLinkInput
	if !parse(w, r, &in) {
		return
	}
	digest, valid := mailTokenDigest(in.Token)
	if !valid || !validAuthPassword(in.Password) {
		badAuthLink(w)
		return
	}
	if !s.authRate(w, r, "verify", "", "", &digest) || !s.limitAuthWork(w) {
		return
	}
	defer func() { <-s.authSlots }()
	ctx := r.Context()
	var prior []byte
	e := s.db.QueryRowContext(ctx, "SELECT password_hash FROM pending_registrations WHERE token_digest=$1 AND token_expires>clock_timestamp() AND expires>clock_timestamp()", digest[:]).Scan(&prior)
	missing := errors.Is(e, sql.ErrNoRows)
	if missing {
		prior = s.dummy
	} else if !cleanAuthError(w, e) {
		return
	}
	if bcrypt.CompareHashAndPassword(prior, []byte(in.Password)) != nil || missing {
		badAuthLink(w)
		return
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if !cleanAuthError(w, e) {
		return
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", authAdmissionLock); !cleanAuthError(w, e) {
		return
	}
	if !s.registration.open() {
		registrationClosed(w)
		return
	}
	var hash []byte
	var u user
	e = tx.QueryRowContext(ctx, "SELECT email,username,name,password_hash FROM pending_registrations WHERE token_digest=$1 AND token_expires>clock_timestamp() AND expires>clock_timestamp() FOR UPDATE", digest[:]).Scan(&u.Email, &u.Username, &u.Name, &hash)
	if errors.Is(e, sql.ErrNoRows) || e == nil && !bytes.Equal(hash, prior) {
		badAuthLink(w)
		return
	}
	if !cleanAuthError(w, e) {
		return
	}
	var n int
	if !cleanAuthError(w, tx.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&n)) {
		return
	}
	cap := authDefaultAccountCap
	if s.authFlow != nil {
		cap = s.authFlow.accountCap
	}
	if n >= cap {
		registrationClosed(w)
		return
	}
	var uid int64
	e = tx.QueryRowContext(ctx, `INSERT INTO users(name,username,email,password_hash,email_verification_state,email_verified_at)
 VALUES($1,$2,$3,$4,'verified',clock_timestamp()) ON CONFLICT DO NOTHING RETURNING id`, u.Name, u.Username, u.Email, hash).Scan(&uid)
	if errors.Is(e, sql.ErrNoRows) {
		badAuthLink(w)
		return
	}
	if !cleanAuthError(w, e) {
		return
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM pending_registrations WHERE token_digest=$1", digest[:]); !cleanAuthError(w, e) {
		return
	}
	if !s.registration.open() {
		registrationClosed(w)
		return
	}
	if !cleanAuthError(w, tx.Commit()) {
		return
	}
	send(w, ok)
}
func (s *server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in mailLinkInput
	if !parse(w, r, &in) {
		return
	}
	digest, valid := mailTokenDigest(in.Token)
	if !valid || !validAuthPassword(in.Password) {
		badAuthLink(w)
		return
	}
	if !s.authRate(w, r, "reset", "", "", &digest) || !s.limitAuthWork(w) {
		return
	}
	defer func() { <-s.authSlots }()
	next, e := bcrypt.GenerateFromPassword([]byte(in.Password), cost)
	if !cleanAuthError(w, e) {
		return
	}
	ctx := r.Context()
	var uid int64
	e = s.db.QueryRowContext(ctx, "SELECT account FROM password_reset_tokens WHERE token_digest=$1 AND expires>clock_timestamp()", digest[:]).Scan(&uid)
	if errors.Is(e, sql.ErrNoRows) {
		badAuthLink(w)
		return
	}
	if !cleanAuthError(w, e) {
		return
	}
	// Same lock order as login/ordinary password change/media session revoke.
	s.voice.mu.Lock()
	defer s.voice.mu.Unlock()
	tx, e := s.db.BeginTx(ctx, nil)
	if !cleanAuthError(w, e) {
		return
	}
	defer tx.Rollback()
	var state string
	e = tx.QueryRowContext(ctx, "SELECT email_verification_state FROM users WHERE id=$1 FOR UPDATE", uid).Scan(&state)
	if errors.Is(e, sql.ErrNoRows) || e == nil && state != "verified" {
		badAuthLink(w)
		return
	}
	if !cleanAuthError(w, e) {
		return
	}
	var n int
	e = tx.QueryRowContext(ctx, "DELETE FROM password_reset_tokens WHERE account=$1 AND token_digest=$2 AND expires>clock_timestamp() RETURNING 1", uid, digest[:]).Scan(&n)
	if errors.Is(e, sql.ErrNoRows) {
		badAuthLink(w)
		return
	}
	if !cleanAuthError(w, e) {
		return
	}
	if _, e = tx.ExecContext(ctx, "UPDATE users SET password_hash=$2,password_changed_at=clock_timestamp() WHERE id=$1", uid, next); !cleanAuthError(w, e) {
		return
	}
	rows, e := tx.QueryContext(ctx, "DELETE FROM sessions WHERE account=$1 RETURNING digest", uid)
	if !cleanAuthError(w, e) {
		return
	}
	var revoked [][32]byte
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			cleanAuthError(w, e)
			return
		}
		revoked = append(revoked, [32]byte(raw))
	}
	e = rows.Err()
	rows.Close()
	if !cleanAuthError(w, e) || !cleanAuthError(w, tx.Commit()) {
		return
	}
	s.revokeAccountSessions(ctx, uid, revoked)
	s.setCookie(w, "", -1)
	send(w, ok)
}
