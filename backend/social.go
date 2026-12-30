package main

import (
	"net/http"
	"strings"
	"time"
)

var contactEvent = map[string]string{"type": "contacts"}

func (s *server) search(w http.ResponseWriter, r *http.Request, a session) {
	users := []user{}
	raw := strings.TrimSpace(r.URL.Query().Get("q"))
	exact := strings.HasPrefix(raw, "@")
	q := strings.ToLower(raw)
	if exact {
		q = normalizeHandle(raw)
	}
	if q == "" || !validText(q, 254) {
		send(w, users)
		return
	}
	// Keep Cyrillic search case insensitive even under the lab's C locale.
	query := `SELECT id,name,username,bio,avatar,created_at FROM public_profiles WHERE id<>$1 AND
 (strpos(username,$2)>0 OR strpos(lower(translate(name,
 'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯ','абвгдеёжзийклмнопрстуфхцчшщъыьэюя')),$2)>0)
 ORDER BY name,id LIMIT 50`
	if exact {
		query = "SELECT id,name,username,bio,avatar,created_at FROM public_profiles WHERE id<>$1 AND username=$2"
	}
	rows, e := s.db.QueryContext(r.Context(), query, a.uid, q)
	if !check(w, e) {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var u user
		if !check(w, rows.Scan(u.public()...)) {
			return
		}
		users = append(users, u)
	}
	if check(w, rows.Err()) {
		send(w, users)
	}
}
func (s *server) contacts(w http.ResponseWriter, r *http.Request, a session) {
	out := map[string][]user{"blocked": {}, "friends": {}, "incoming": {}, "outgoing": {}}
	rows, e := s.db.QueryContext(r.Context(), `SELECT u.id,u.name,u.username,u.bio,u.avatar,u.created_at,
 CASE WHEN c.accepted THEN 'friends' WHEN c.requester=$1 THEN 'outgoing' ELSE 'incoming' END
 FROM contacts c JOIN public_profiles u ON u.id=CASE WHEN c.a=$1 THEN c.b ELSE c.a END
 WHERE (c.a=$1 OR c.b=$1) AND NOT inactive
 UNION ALL SELECT u.id,u.name,u.username,u.bio,u.avatar,u.created_at,'blocked' FROM public_profiles u JOIN blocked_users b ON u.id=b.target WHERE b.account=$1 ORDER BY 2,1`, a.uid)
	if !check(w, e) {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var u user
		var kind string
		if !check(w, rows.Scan(append(u.public(), &kind)...)) {
			return
		}
		if kind == "friends" {
			online := s.hub.online(u.ID)
			u.Online = &online
		}
		out[kind] = append(out[kind], u)
	}
	if check(w, rows.Err()) {
		send(w, out)
	}
}

type message struct {
	ID        int64     `json:"id"`
	From      int64     `json:"from"`
	To        int64     `json:"to"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
}

func (m *message) fields() []any { return []any{&m.ID, &m.From, &m.To, &m.Text, &m.CreatedAt} }

type chat struct {
	Unread int64   `json:"unread"`
	Peer   user    `json:"peer"`
	Last   message `json:"last"`
}

func (s *server) chats(w http.ResponseWriter, r *http.Request, a session) {
	out := []chat{}
	rows, e := s.db.QueryContext(r.Context(), `SELECT (SELECT count(*) FROM messages z WHERE z.a=c.a AND z.b=c.b AND NOT z.deleted AND z.recipient=$1 AND z.id>coalesce(d.seen,0)),u.id,u.name,u.username,u.bio,u.avatar,u.created_at,m.id,m.sender,m.recipient,m.body,m.sent
 FROM contacts c JOIN public_profiles u ON u.id=CASE WHEN c.a=$1 THEN c.b ELSE c.a END
 LEFT JOIN dm_reads d ON d.account=$1 AND d.peer=u.id
 CROSS JOIN LATERAL (SELECT * FROM messages WHERE a=c.a AND b=c.b ORDER BY id DESC LIMIT 1) m
 WHERE c.accepted AND (c.a=$1 OR c.b=$1) ORDER BY m.id DESC`, a.uid)
	if !check(w, e) {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var c chat
		if !check(w, rows.Scan(append(append([]any{&c.Unread}, c.Peer.public()...), c.Last.fields()...)...)) {
			return
		}
		out = append(out, c)
	}
	if check(w, rows.Err()) {
		send(w, out)
	}
}
func (s *server) dmRead(w http.ResponseWriter, r *http.Request, a session) {
	p, valid := peer(w, r, a.uid)
	if !valid {
		return
	}
	var in struct{ MessageID int64 }
	if !parse(w, r, &in) {
		return
	}
	ctx := r.Context()
	var visible bool
	e := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM messages m JOIN contacts c USING(a,b)
 WHERE m.a=$1 AND m.b=$2 AND c.accepted AND m.id=$3)`, min(p, a.uid), max(p, a.uid), in.MessageID).Scan(&visible)
	if !check(w, e) {
		return
	}
	if !visible {
		fail(w, 403, "Сообщение недоступно")
		return
	}
	res, e := s.db.ExecContext(ctx, `INSERT INTO dm_reads(account,peer,seen) VALUES($1,$2,$3)
 ON CONFLICT(account,peer) DO UPDATE SET seen=excluded.seen WHERE dm_reads.seen<excluded.seen`, a.uid, p, in.MessageID)
	if !check(w, e) {
		return
	}
	n, e := res.RowsAffected()
	if !check(w, e) {
		return
	}
	if n > 0 {
		s.hub.notify(map[string]string{"type": "chats"}, a.uid)
	}
	send(w, ok)
}
