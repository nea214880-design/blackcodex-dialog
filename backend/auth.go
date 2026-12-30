package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

type user struct {
	Avatar    string     `json:"avatar,omitempty"`
	CreatedAt *time.Time `json:"createdAt"`
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Username  string     `json:"username"`
	Bio       string     `json:"bio"`
	Online    *bool      `json:"online,omitempty"`
	Email     string     `json:"email,omitempty"`
}

func (u *user) public() []any {
	return []any{&u.ID, &u.Name, &u.Username, &u.Bio, &u.Avatar, &u.CreatedAt}
}

type session struct {
	uid     int64
	hash    [32]byte
	expires time.Time
}

func (s *server) cookieHash(r *http.Request) [32]byte {
	c, e := r.Cookie(s.cookie)
	if e != nil {
		return [32]byte{}
	}
	return sha256.Sum256([]byte(c.Value))
}
func (s *server) require(next func(http.ResponseWriter, *http.Request, session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a := session{hash: s.cookieHash(r)}
		e := s.db.QueryRowContext(r.Context(), "SELECT account,expires FROM sessions WHERE digest=$1 AND expires>now()", a.hash[:]).Scan(&a.uid, &a.expires)
		if errors.Is(e, sql.ErrNoRows) {
			fail(w, 401, "Войдите в аккаунт")
			return
		}
		if check(w, e) {
			if s.limitAction(w, r, a) {
				return
			}
			next(w, r, a)
		}
	}
}
func (s *server) setCookie(w http.ResponseWriter, value string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: value, Path: "/api/", Secure: s.deployment.public(), HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: seconds})
}
func (s *server) logout(w http.ResponseWriter, r *http.Request, a session) {
	s.mutateSessions(w, r, a, func(ctx context.Context, tx *sql.Tx, _ []byte) (*sql.Rows, error) {
		return tx.QueryContext(ctx, "DELETE FROM sessions WHERE account=$1 AND digest=$2 RETURNING digest", a.uid, a.hash[:])
	}, true)
}
func token() string { var b [32]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

const cost = 12

func dummyPassword() []byte {
	h, e := bcrypt.GenerateFromPassword([]byte(token()), cost)
	if e != nil {
		panic(e)
	}
	return h
}

var handle = regexp.MustCompile("^[A-Za-z0-9_-]{3,32}$")

// Validate before case folding: avoid accepting Unicode lookalikes.
func normalizeHandle(raw string) string {
	h := strings.TrimPrefix(strings.TrimSpace(raw), "@")
	if !handle.MatchString(h) {
		return ""
	}
	return strings.ToLower(h)
}

func validText(v string, n int) bool {
	return utf8.RuneCountInString(v) <= n && strings.IndexFunc(v, unicode.IsControl) == -1
}
func normalizeProfile(u *user) string {
	u.Name = strings.TrimSpace(u.Name)
	u.Bio = strings.TrimSpace(u.Bio)
	u.Username = normalizeHandle(u.Username)
	if u.Name == "" || !validText(u.Name, 64) || !validText(u.Bio, 240) {
		return "Проверьте имя и описание профиля"
	}
	if u.Username == "" {
		return "Имя пользователя: от 3 до 32 латинских букв, цифр, дефисов или подчёркиваний"
	}
	return ""
}
func validProfile(w http.ResponseWriter, u *user) bool {
	if message := normalizeProfile(u); message != "" {
		fail(w, 400, message)
		return false
	}
	return true
}
func (s *server) auth(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/register" {
		s.register(w, r)
		return
	}
	// Keep the existing inexpensive process-local admission guard, plus
	// durable DB rate limits so restart cannot reset the credential budget.
	if s.deployment.public() && !s.loginIPs.allow(time.Now(), r.Header.Get("X-Real-IP")) {
		authTooMany(w)
		return
	}
	var in accountInput
	if !parse(w, r, &in) {
		return
	}
	u := user{Email: strings.ToLower(strings.TrimSpace(in.Email))}
	// Keep historical login address syntax unchanged for grandfathered accounts.
	addr, e := mail.ParseAddress(u.Email)
	if e != nil || addr.Address != u.Email || len(u.Email) > 254 {
		fail(w, 400, "Проверьте адрес почты")
		return
	}
	if !validAuthPassword(in.Password) {
		fail(w, 400, "Пароль: от 8 символов до 72 байт")
		return
	}
	if !s.authLimit.allow(time.Now(), u.Email) {
		authTooMany(w)
		return
	}
	if !s.authRate(w, r, "login", u.Email, "", nil) || !s.limitAuthWork(w) {
		return
	}
	defer func() { <-s.authSlots }()
	ctx := r.Context()
	var hash []byte
	e = s.db.QueryRowContext(ctx, "SELECT id,name,username,bio,coalesce('/api/files/'||avatar_key,''),created_at,password_hash FROM users WHERE email=$1", u.Email).Scan(append(u.public(), &hash)...)
	missing := errors.Is(e, sql.ErrNoRows)
	if missing {
		hash = s.dummy
	} else if !check(w, e) {
		return
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || missing {
		fail(w, 401, "Неверная почта или пароль")
		return
	}
	s.voice.mu.Lock()
	defer s.voice.mu.Unlock()
	tx, e := s.db.BeginTx(ctx, nil)
	if !check(w, e) {
		return
	}
	defer tx.Rollback()
	var current []byte
	e = tx.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=$1 FOR UPDATE", u.ID).Scan(&current)
	if errors.Is(e, sql.ErrNoRows) || e == nil && !bytes.Equal(current, hash) {
		fail(w, 401, "Неверная почта или пароль")
		return
	}
	if !check(w, e) {
		return
	}
	prev := s.cookieHash(r)
	var previousUID int64
	e = tx.QueryRowContext(ctx, "SELECT account FROM sessions WHERE digest=$1", prev[:]).Scan(&previousUID)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		check(w, e)
		return
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM sessions WHERE digest=$1 OR expires<=now()", prev[:]); !check(w, e) {
		return
	}
	raw := token()
	digest := sha256.Sum256([]byte(raw))
	if _, e = tx.ExecContext(ctx, "INSERT INTO sessions(digest,account,expires) VALUES($1,$2,now()+interval '168 hours')", digest[:], u.ID); !check(w, e) {
		return
	}
	if !check(w, tx.Commit()) {
		return
	}
	s.hub.revoke(prev)
	if previousUID != 0 {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		if e := s.cleanupRevokedVoice(cleanup, session{uid: previousUID, hash: prev}); e != nil {
			log.Print("session rotation: media cleanup pending; voice sweep will retry")
		}
		cancel()
	}
	s.setCookie(w, raw, 7*86400)
	send(w, u)
}
func (s *server) me(w http.ResponseWriter, r *http.Request, a session) {
	var u user
	ctx := r.Context()
	e := s.db.QueryRowContext(ctx, "SELECT id,name,username,bio,coalesce('/api/files/'||avatar_key,''),created_at,email FROM users WHERE id=$1", a.uid).Scan(append(u.public(), &u.Email)...)
	if !check(w, e) {
		return
	}
	if r.Method == "PATCH" {
		var patch struct{ Name, Username, Bio *string }
		if !parse(w, r, &patch) {
			return
		}
		if patch.Name != nil {
			u.Name = *patch.Name
		}
		if patch.Username != nil {
			u.Username = *patch.Username
		}
		if patch.Bio != nil {
			u.Bio = *patch.Bio
		}
		if !validProfile(w, &u) {
			return
		}
		_, e = s.db.ExecContext(ctx, "UPDATE users SET name=$2,username=$3,bio=$4 WHERE id=$1", a.uid, u.Name, u.Username, u.Bio)
		if !check(w, e) {
			return
		}
		s.profileChanged(ctx, a.uid)
	}
	send(w, u)
}
