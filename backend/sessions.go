package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

var sessionID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func (s *server) sessionsList(w http.ResponseWriter, r *http.Request, a session) {
	type summary struct {
		ID        string     `json:"id"`
		Current   bool       `json:"current"`
		CreatedAt *time.Time `json:"createdAt"`
		Expires   time.Time  `json:"expires"`
	}
	rows, e := s.db.QueryContext(r.Context(), `SELECT public_id::text,digest=$2,created_at,expires
 FROM sessions WHERE account=$1 AND expires>now() ORDER BY (digest=$2) DESC, expires DESC, public_id`, a.uid, a.hash[:])
	if !check(w, e) {
		return
	}
	defer rows.Close()
	list := make([]summary, 0)
	for rows.Next() {
		var v summary
		if !check(w, rows.Scan(&v.ID, &v.Current, &v.CreatedAt, &v.Expires)) {
			return
		}
		list = append(list, v)
	}
	if check(w, rows.Err()) {
		send(w, list)
	}
}

// Serialize session administration with media token issuance. Recheck the
// authenticating session after obtaining the locks, before mutating anything.
func (s *server) mutateSessions(w http.ResponseWriter, r *http.Request, a session, action func(context.Context, *sql.Tx, []byte) (*sql.Rows, error), clear bool) {
	s.voice.mu.Lock()
	defer s.voice.mu.Unlock()
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if !check(w, e) {
		return
	}
	defer tx.Rollback()
	var hash []byte
	e = tx.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=$1 FOR UPDATE", a.uid).Scan(&hash)
	if errors.Is(e, sql.ErrNoRows) {
		fail(w, 401, "Войдите в аккаунт")
		return
	}
	if !check(w, e) {
		return
	}
	var live bool
	if !check(w, tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sessions WHERE digest=$1 AND account=$2 AND expires>now())", a.hash[:], a.uid).Scan(&live)) {
		return
	}
	if !live {
		fail(w, 401, "Войдите в аккаунт")
		return
	}
	rows, e := action(ctx, tx, hash)
	if errors.Is(e, errPasswordChanged) {
		fail(w, 409, "Пароль изменился. Повторите операцию.")
		return
	}
	if !check(w, e) {
		return
	}
	var revoked [][32]byte
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			check(w, e)
			return
		}
		revoked = append(revoked, [32]byte(raw))
	}
	e = rows.Err()
	rows.Close()
	if !check(w, e) || !check(w, tx.Commit()) {
		return
	}
	s.revokeAccountSessions(ctx, a.uid, revoked)
	if clear {
		s.setCookie(w, "", -1)
	}
	send(w, ok)
}

// Caller holds voice.mu and has committed DB session revocation.
func (s *server) revokeAccountSessions(ctx context.Context, uid int64, revoked [][32]byte) {
	for _, id := range revoked {
		s.hub.revoke(id)
	}
	// At most one media lease belongs to this user. Detach cleanup from the
	// HTTP request so client cancellation cannot skip it after database commit.
	for _, id := range revoked {
		if lease := s.voice.leases[uid]; lease.callID != 0 && lease.hash == id {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			if e := s.cleanupRevokedVoice(cleanup, session{uid: uid, hash: id}); e != nil {
				log.Print("session revocation: media cleanup pending; voice sweep will retry")
			}
			cancel()
			break
		}
	}
}

func (s *server) sessionsRevoke(w http.ResponseWriter, r *http.Request, a session) {
	id := r.PathValue("id")
	if id == "others" {
		s.mutateSessions(w, r, a, func(ctx context.Context, tx *sql.Tx, _ []byte) (*sql.Rows, error) {
			return tx.QueryContext(ctx, "DELETE FROM sessions WHERE account=$1 AND digest<>$2 RETURNING digest", a.uid, a.hash[:])
		}, false)
		return
	}
	if !sessionID.MatchString(id) {
		fail(w, 400, "Некорректный идентификатор сеанса")
		return
	}
	// Current session has a dedicated logout action.
	s.mutateSessions(w, r, a, func(ctx context.Context, tx *sql.Tx, _ []byte) (*sql.Rows, error) {
		return tx.QueryContext(ctx, "DELETE FROM sessions WHERE account=$1 AND digest<>$2 AND public_id=$3::uuid RETURNING digest", a.uid, a.hash[:], id)
	}, false)
}

var errPasswordChanged = errors.New("password changed")

func (s *server) changePassword(w http.ResponseWriter, r *http.Request, a session) {
	var in struct{ CurrentPassword, NewPassword string }
	if !parse(w, r, &in) {
		return
	}
	if len(in.CurrentPassword) > 72 || len(in.NewPassword) > 72 || utf8.RuneCountInString(in.NewPassword) < 8 || strings.TrimSpace(in.NewPassword) == "" || in.NewPassword == in.CurrentPassword {
		fail(w, 400, "Проверьте новый пароль")
		return
	}
	if !s.authRate(w, r, "change", strconv.FormatInt(a.uid, 10), "", nil) {
		return
	}
	select {
	case s.authSlots <- struct{}{}:
		defer func() { <-s.authSlots }()
	default:
		fail(w, 429, "Попробуйте ещё раз позже")
		return
	}
	var prior []byte
	if !check(w, s.db.QueryRowContext(r.Context(), "SELECT password_hash FROM users WHERE id=$1", a.uid).Scan(&prior)) {
		return
	}
	if bcrypt.CompareHashAndPassword(prior, []byte(in.CurrentPassword)) != nil {
		fail(w, 400, "Неверный текущий пароль")
		return
	}
	next, e := bcrypt.GenerateFromPassword([]byte(in.NewPassword), cost)
	if !check(w, e) {
		return
	}
	s.mutateSessions(w, r, a, func(ctx context.Context, tx *sql.Tx, locked []byte) (*sql.Rows, error) {
		if !bytes.Equal(locked, prior) {
			return nil, errPasswordChanged
		}
		if _, e := tx.ExecContext(ctx, "UPDATE users SET password_hash=$2,password_changed_at=clock_timestamp() WHERE id=$1", a.uid, next); e != nil {
			return nil, e
		}
		if _, e := tx.ExecContext(ctx, "DELETE FROM password_reset_tokens WHERE account=$1", a.uid); e != nil {
			return nil, e
		}
		return tx.QueryContext(ctx, "DELETE FROM sessions WHERE account=$1 RETURNING digest", a.uid)
	}, true)
}

// Called with voice.mu held. Existing call cleanup queues room deletion on
// RoomService failure; the sweeper checks sessions against the database and
// retries failed room deletions. Never report that the SFU confirmed removal
// based only on session invalidation.
func (s *server) cleanupRevokedVoice(ctx context.Context, a session) error {
	lease := s.voice.leases[a.uid]
	if lease.callID == 0 || lease.hash != a.hash {
		return nil
	}
	calls, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE NOT closed AND id=$1", lease.callID)
	if e != nil {
		return e
	}
	if len(calls) != 1 {
		return nil
	}
	c := &calls[0]
	if p := c.member(a.uid); p != nil {
		return s.dropVoice(ctx, c, p)
	}
	return nil
}
