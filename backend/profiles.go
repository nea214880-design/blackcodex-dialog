package main

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"time"
)

func (h *hub) online(uid int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		if c.uid == uid && time.Now().Before(c.expires) {
			return true
		}
	}
	return false
}
func (s *server) profile(w http.ResponseWriter, r *http.Request, a session) {
	uid, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil || uid <= 0 {
		fail(w, 400, "Неверный пользователь")
		return
	}
	var p struct {
		user
		Online    bool   `json:"online"`
		Mutual    []user `json:"mutual"`
		Blocked   bool   `json:"blocked"`
		BlockedBy bool   `json:"blockedBy"`
	}
	p.Mutual = []user{}
	ctx := r.Context()
	e = s.db.QueryRowContext(ctx, `SELECT id,name,username,bio,avatar,created_at,
 EXISTS(SELECT 1 FROM blocked_users WHERE account=$1 AND target=$2),
 EXISTS(SELECT 1 FROM blocked_users WHERE account=$2 AND target=$1)
 FROM public_profiles WHERE id=$2`, a.uid, uid).Scan(append(p.public(), &p.Blocked, &p.BlockedBy)...)
	if !check(w, e) {
		return
	}
	if !p.Blocked && !p.BlockedBy {
		p.Online = s.hub.online(uid)
		if uid != a.uid {
			rows, e := s.db.QueryContext(ctx, `SELECT u.id,u.name,u.username,u.bio,u.avatar,u.created_at FROM public_profiles u
 JOIN contacts c ON c.a=least(u.id,$1) AND c.b=greatest(u.id,$1) AND c.accepted
 JOIN contacts d ON d.a=least(u.id,$2) AND d.b=greatest(u.id,$2) AND d.accepted ORDER BY u.name,u.id`, a.uid, uid)
			if !check(w, e) {
				return
			}
			defer rows.Close()
			for rows.Next() {
				var u user
				if !check(w, rows.Scan(u.public()...)) {
					return
				}
				p.Mutual = append(p.Mutual, u)
			}
			if !check(w, rows.Err()) {
				return
			}
		}
	}
	send(w, p)
}
func (s *server) avatar(w http.ResponseWriter, r *http.Request, a session) {
	var up *upload
	attempted := false
	if r.Method == "POST" {
		var valid bool
		up, valid = receiveFile(w, r, true)
		if !valid {
			return
		}
		defer func() {
			if !attempted {
				up.discard()
			}
		}()
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if !check(w, e) {
		return
	}
	defer tx.Rollback()
	var key any
	if up != nil {
		key, e = up.save(ctx, tx, a.uid)
		if e != nil {
			storageError(w, e)
			return
		}
	}
	_, e = tx.ExecContext(ctx, "UPDATE users SET avatar_key=$1 WHERE id=$2", key, a.uid)
	if !check(w, e) {
		return
	}
	attempted = true
	if !check(w, tx.Commit()) {
		return
	}
	s.profileChanged(ctx, a.uid)
	s.me(w, r, a)
}
func (s *server) profileChanged(ctx context.Context, id int64) {
	ids := []int64{id}
	rows, e := s.db.QueryContext(ctx, `SELECT CASE WHEN a=$1 THEN b ELSE a END FROM contacts WHERE (a=$1 OR b=$1) AND NOT inactive
 UNION SELECT m.account FROM group_members m JOIN group_members self USING(group_id) WHERE self.account=$1`, id)
	if e == nil {
		defer rows.Close()
		for rows.Next() {
			var uid int64
			if rows.Scan(&uid) == nil {
				ids = append(ids, uid)
			}
		}
	}
	s.hub.notify(map[string]string{"type": "refresh"}, ids...)
}
func fileVisible(ctx context.Context, db *sql.DB, uid int64, key string) (bool, error) {
	var allowed bool
	e := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE avatar_key=$2)
 OR EXISTS(SELECT 1 FROM messages m JOIN contacts c USING(a,b) WHERE m.file_key=$2 AND NOT m.deleted AND c.accepted AND $1 IN(m.sender,m.recipient))
 OR EXISTS(SELECT 1 FROM group_messages z JOIN group_members g USING(group_id) WHERE z.file_key=$2 AND NOT z.deleted AND g.account=$1 AND z.id>g.joined_after)`, uid, key).Scan(&allowed)
	return allowed, e
}

func (s *server) friend(w http.ResponseWriter, r *http.Request, a session) {
	revokeVoice := r.PathValue("action") == "block" || r.PathValue("action") == "remove"
	if revokeVoice {
		s.voice.mu.Lock()
		defer s.voice.mu.Unlock()
	}

	p, valid := peer(w, r, a.uid)
	if !valid {
		return
	}
	lo, hi := min(a.uid, p), max(a.uid, p)
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if !check(w, e) {
		return
	}
	defer tx.Rollback()
	_, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,9))", strconv.FormatInt(lo, 10)+":"+strconv.FormatInt(hi, 10))
	if !check(w, e) {
		return
	}
	action := r.PathValue("action")
	var query string
	switch action {
	case "request", "accept":
		var blocked bool
		e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM blocked_users WHERE (account=$1 AND target=$2) OR (account=$2 AND target=$1))", a.uid, p).Scan(&blocked)
		if !check(w, e) {
			return
		}
		if blocked {
			fail(w, 403, "Запрос недоступен")
			return
		}
		if action == "request" {
			query = "INSERT INTO contacts(a,b,requester) VALUES($1,$2,$3) ON CONFLICT(a,b) DO UPDATE SET requester=excluded.requester,inactive=false WHERE contacts.inactive"
		} else {
			query = "UPDATE contacts SET accepted=true WHERE a=$1 AND b=$2 AND requester<>$3 AND NOT accepted AND NOT inactive"
		}
	case "reject":
		query = "UPDATE contacts SET inactive=true WHERE a=$1 AND b=$2 AND requester<>$3 AND NOT accepted AND NOT inactive"
	case "remove":
		query = "UPDATE contacts SET inactive=true,accepted=false WHERE a=$1 AND b=$2 AND $3 IN(a,b) AND accepted"
	case "block":
		_, e = tx.ExecContext(ctx, "UPDATE contacts SET inactive=true,accepted=false WHERE a=$1 AND b=$2", lo, hi)
		if !check(w, e) {
			return
		}
		query = "INSERT INTO blocked_users(account,target) VALUES($1,$2) ON CONFLICT DO NOTHING"
	case "unblock":
		query = "DELETE FROM blocked_users WHERE account=$1 AND target=$2"
	default:
		fail(w, 404, "Неизвестное действие")
		return
	}
	args := []any{lo, hi, a.uid}
	if action == "block" || action == "unblock" {
		args = []any{a.uid, p}
	}
	result, e := tx.ExecContext(ctx, query, args...)
	if !check(w, e) {
		return
	}
	n, e := result.RowsAffected()
	if !check(w, e) {
		return
	}
	if n != 1 {
		fail(w, 409, "Действие уже выполнено или недоступно")
		return
	}
	if action == "block" || action == "remove" {
		_, e = tx.ExecContext(ctx, "DELETE FROM schedules WHERE NOT is_group AND ((sender=$1 AND target=$2) OR (sender=$2 AND target=$1))", a.uid, p)
		if !check(w, e) {
			return
		}
	}
	if !check(w, tx.Commit()) {
		return
	}
	if revokeVoice {
		s.friendVoiceChanged(ctx, a.uid, p, action == "block")
	}
	s.hub.notify(contactEvent, a.uid, p)
	s.hub.notify(map[string]string{"type": "refresh"}, a.uid, p)
	send(w, ok)
}
