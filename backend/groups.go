package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type groupMessage struct {
	ID        int64     `json:"id"`
	GroupID   int64     `json:"groupId"`
	From      int64     `json:"from"`
	FromName  string    `json:"fromName"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
}

func (m *groupMessage) fields() []any {
	return []any{&m.ID, &m.GroupID, &m.From, &m.FromName, &m.Text, &m.CreatedAt}
}

type group struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	OwnerID   int64           `json:"ownerId"`
	CreatedAt time.Time       `json:"createdAt"`
	Members   json.RawMessage `json:"members"`
	Last      json.RawMessage `json:"last"`
	Unread    int64           `json:"unread"`
}
type groupReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// A single snapshot for membership, read cursor, public roster and last message.
// Each (re)join starts a new visibility window, including message previews.
func selectGroups(ctx context.Context, q groupReader, uid, id int64) ([]group, error) {
	rows, e := q.QueryContext(ctx, `
 SELECT g.id,g.name,g.owner_id,g.created_at,
 (SELECT json_agg(json_build_object(
 'id',u.id,'name',u.name,'username',u.username,'bio',u.bio,'avatar',u.avatar,'createdAt',u.created_at,
 'role',CASE WHEN u.id=g.owner_id THEN 'owner' ELSE 'member' END)
 ORDER BY (u.id=g.owner_id) DESC,u.name,u.id)
 FROM group_members m JOIN public_profiles u ON u.id=m.account WHERE m.group_id=g.id),
 CASE WHEN l.id IS NULL THEN 'null'::json ELSE json_build_object(
 'id',l.id,'groupId',g.id,'from',l.sender,'fromName',l.name,'text',l.body,'createdAt',l.sent) END,
 (SELECT count(*) FROM group_messages z WHERE z.group_id=g.id AND NOT z.deleted AND z.id>me.seen AND z.sender<>me.account)
 FROM group_members me JOIN dialog_groups g ON me.group_id=g.id
 LEFT JOIN LATERAL (
 SELECT m.id,m.sender,m.body,m.sent,u.name FROM group_messages m JOIN users u ON u.id=m.sender
 WHERE m.group_id=g.id AND m.id>me.joined_after ORDER BY m.id DESC LIMIT 1
 ) l ON true
 WHERE me.account=$1 AND ($2::bigint=0 OR g.id=$2) AND g.archived_at IS NULL
 ORDER BY coalesce(l.sent,g.created_at) DESC,g.id DESC`, uid, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	result := []group{}
	for rows.Next() {
		var g group
		var roster, last []byte
		if e = rows.Scan(&g.ID, &g.Name, &g.OwnerID, &g.CreatedAt, &roster, &last, &g.Unread); e != nil {
			return nil, e
		}
		g.Members = roster
		g.Last = last
		result = append(result, g)
	}
	return result, rows.Err()
}
func groupID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil || id <= 0 {
		fail(w, 400, "Неверная группа")
		return 0, false
	}
	return id, true
}
func denied(w http.ResponseWriter) { fail(w, 403, "Группа недоступна") }
func (s *server) groups(w http.ResponseWriter, r *http.Request, a session) {
	var id int64
	if r.PathValue("id") != "" {
		var valid bool
		id, valid = groupID(w, r)
		if !valid {
			return
		}
	}
	result, e := selectGroups(r.Context(), s.db, a.uid, id)
	if !check(w, e) {
		return
	}
	if id == 0 {
		send(w, result)
		return
	}
	if len(result) == 0 {
		denied(w)
		return
	}
	send(w, result[0])
}

const groupLimit = 64

func validTitle(w http.ResponseWriter, name string) bool {
	if name == "" || !validText(name, 64) {
		fail(w, 400, "Название группы: от 1 до 64 символов")
		return false
	}
	return true
}
func addFriend(ctx context.Context, w http.ResponseWriter, tx *sql.Tx, id, owner, target int64) bool {
	result, e := tx.ExecContext(ctx, `
 INSERT INTO group_members(group_id,account,joined_after,seen)
 SELECT $1,$2,h.boundary,h.boundary FROM (SELECT coalesce(max(id),0) AS boundary FROM group_messages WHERE group_id=$1) h
 WHERE EXISTS(SELECT 1 FROM contacts WHERE a=$3 AND b=$4 AND accepted)`, id, target, min(owner, target), max(owner, target))
	if !check(w, e) {
		return false
	}
	n, e := result.RowsAffected()
	if !check(w, e) {
		return false
	}
	if n != 1 {
		fail(w, 403, "Добавлять можно только друзей")
		return false
	}
	return true
}
func (s *server) refreshGroup(id int64, ids []int64) {
	s.hub.notify(map[string]any{"type": "groups", "groupId": id}, ids...)
}
func (s *server) createGroup(w http.ResponseWriter, r *http.Request, a session) {
	var in struct {
		Name      string
		MemberIDs []int64
	}
	if !parse(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if !validTitle(w, in.Name) {
		return
	}
	if len(in.MemberIDs) < 1 || len(in.MemberIDs) >= groupLimit {
		fail(w, 400, "Выберите от 1 до 63 друзей")
		return
	}
	included := map[int64]bool{}
	for _, uid := range in.MemberIDs {
		if uid <= 0 || uid == a.uid {
			fail(w, 400, "Неверный участник")
			return
		}
		if included[uid] {
			fail(w, 409, "Участник указан дважды")
			return
		}
		included[uid] = true
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if !check(w, e) {
		return
	}
	defer tx.Rollback()
	var id int64
	e = tx.QueryRowContext(ctx, "INSERT INTO dialog_groups(name,owner_id) VALUES($1,$2) RETURNING id", in.Name, a.uid).Scan(&id)
	if !check(w, e) {
		return
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO group_members(group_id,account) VALUES($1,$2)", id, a.uid)
	if !check(w, e) {
		return
	}
	for _, target := range in.MemberIDs {
		if !addFriend(ctx, w, tx, id, a.uid, target) {
			return
		}
	}
	result, e := selectGroups(ctx, tx, a.uid, id)
	if !check(w, e) || !check(w, tx.Commit()) {
		return
	}
	s.refreshGroup(id, append(in.MemberIDs, a.uid))
	send(w, result[0])
}

type groupEvent struct {
	Type    string       `json:"type"`
	Message groupMessage `json:"message"`
}

// The group row is the serialization point for all writes. In READ COMMITTED,
// the roster is fetched in a *separate* statement after taking the lock.
// Read HTTP input before acquiring a lock; never hold it for browser input.
func (s *server) changeGroup(w http.ResponseWriter, r *http.Request, a session) {
	revokeVoice := r.PathValue("action") == "remove" || r.PathValue("action") == "leave" || r.PathValue("action") == "add"
	if revokeVoice {
		s.voice.mu.Lock()
		defer s.voice.mu.Unlock()
	}

	id, valid := groupID(w, r)
	if !valid {
		return
	}
	action := r.PathValue("action")
	var target, messageID int64
	var name string
	switch action {
	case "":
		var in struct{ Name string }
		if !parse(w, r, &in) {
			return
		}
		name = strings.TrimSpace(in.Name)
		if !validTitle(w, name) {
			return
		}
	case "read":
		var in struct{ MessageID int64 }
		if !parse(w, r, &in) {
			return
		}
		messageID = in.MessageID
	case "leave":
		target = a.uid
	case "add", "transfer", "remove":
		var in struct{ UserID int64 }
		if !parse(w, r, &in) {
			return
		}
		target = in.UserID
		if target <= 0 || target == a.uid {
			fail(w, 400, "Неверный участник")
			return
		}
	default:
		fail(w, 404, "Неизвестное действие")
		return
	}
	ctx := r.Context()
	tx, e := s.db.BeginTx(ctx, nil)
	if !check(w, e) {
		return
	}
	defer tx.Rollback()
	var owner int64
	e = tx.QueryRowContext(ctx, "SELECT owner_id FROM dialog_groups WHERE id=$1 AND archived_at IS NULL FOR UPDATE", id).Scan(&owner)
	if errors.Is(e, sql.ErrNoRows) {
		denied(w)
		return
	}
	if !check(w, e) {
		return
	}
	rows, e := tx.QueryContext(ctx, "SELECT account FROM group_members WHERE group_id=$1", id)
	if !check(w, e) {
		return
	}
	defer rows.Close()
	var ids []int64
	present := map[int64]bool{}
	for rows.Next() {
		var uid int64
		if !check(w, rows.Scan(&uid)) {
			return
		}
		present[uid] = true
		ids = append(ids, uid)
	}
	if !check(w, rows.Err()) {
		return
	}
	if !present[a.uid] {
		denied(w)
		return
	}
	if action != "read" && action != "leave" && owner != a.uid {
		fail(w, 403, "Действие доступно только владельцу")
		return
	}
	switch action {
	case "read":
		var next int64
		e = tx.QueryRowContext(ctx, `SELECT greatest(m.seen,z.id) FROM group_members m JOIN group_messages z USING(group_id)
 WHERE m.group_id=$1 AND m.account=$2 AND z.id=$3 AND z.id>m.joined_after`, id, a.uid, messageID).Scan(&next)
		if errors.Is(e, sql.ErrNoRows) {
			fail(w, 403, "Сообщение недоступно")
			return
		}
		if !check(w, e) {
			return
		}
		res, err := tx.ExecContext(ctx, "UPDATE group_members SET seen=$3 WHERE group_id=$1 AND account=$2 AND seen<$3", id, a.uid, next)
		if !check(w, err) {
			return
		}
		count, err := res.RowsAffected()
		if !check(w, err) || !check(w, tx.Commit()) {
			return
		}
		if count > 0 {
			s.refreshGroup(id, []int64{a.uid})
		}
		send(w, ok)
		return
	case "":
		_, e = tx.ExecContext(ctx, "UPDATE dialog_groups SET name=$2 WHERE id=$1", id, name)
	case "add":
		if present[target] {
			fail(w, 409, "Участник уже в группе")
			return
		}
		if len(ids) >= groupLimit {
			fail(w, 409, "В группе уже 64 участника")
			return
		}
		if !addFriend(ctx, w, tx, id, a.uid, target) {
			return
		}
		ids = append(ids, target)
	case "transfer":
		if !present[target] {
			fail(w, 404, "Участник не найден")
			return
		}
		_, e = tx.ExecContext(ctx, "UPDATE dialog_groups SET owner_id=$2 WHERE id=$1", id, target)
	case "leave", "remove":
		if !present[target] {
			fail(w, 404, "Участник не найден")
			return
		}
		if target == owner {
			if len(ids) > 1 {
				fail(w, 409, "Сначала передайте права владельца другому участнику")
				return
			}
			_, e = tx.ExecContext(ctx, "UPDATE dialog_groups SET owner_id=NULL,archived_at=clock_timestamp() WHERE id=$1", id)
			if !check(w, e) {
				return
			}
		}
		_, e = tx.ExecContext(ctx, "DELETE FROM schedules WHERE is_group AND target=$1 AND sender=$2", id, target)
		if !check(w, e) {
			return
		}
		_, e = tx.ExecContext(ctx, "DELETE FROM group_members WHERE group_id=$1 AND account=$2", id, target)
	}
	if !check(w, e) {
		return
	}
	var response any = ok
	if action != "leave" {
		result, err := selectGroups(ctx, tx, a.uid, id)
		if !check(w, err) {
			return
		}
		response = result[0]
	}
	if !check(w, tx.Commit()) {
		return
	}
	if revokeVoice {
		s.groupVoiceChanged(ctx, id, target, action)
	}
	// Includes the departing user for list invalidation only (no title or payload).
	s.refreshGroup(id, ids)
	send(w, response)
}
