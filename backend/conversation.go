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
	"unicode/utf8"
)

type thread struct {
	uid, target, boundary int64
	group                 bool
	members               []int64
}

func (t *thread) table() string {
	if t.group {
		return "group_messages"
	}
	return "messages"
}

// Serialize changes and membership decisions on the very same record.
// A later snapshot of the roster avoids reading a pre-lock membership.
func (t *thread) lock(ctx context.Context, tx *sql.Tx) error {
	var one int
	if !t.group {
		t.members = []int64{t.uid, t.target}
		return tx.QueryRowContext(ctx, "SELECT 1 FROM contacts WHERE a=$1 AND b=$2 AND accepted FOR UPDATE", min(t.uid, t.target), max(t.uid, t.target)).Scan(&one)
	}
	e := tx.QueryRowContext(ctx, "SELECT 1 FROM dialog_groups WHERE id=$1 AND archived_at IS NULL FOR UPDATE", t.target).Scan(&one)
	if e != nil {
		return e
	}
	rows, e := tx.QueryContext(ctx, "SELECT account,joined_after FROM group_members WHERE group_id=$1", t.target)
	if e != nil {
		return e
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var id, boundary int64
		if e = rows.Scan(&id, &boundary); e != nil {
			return e
		}
		t.members = append(t.members, id)
		if id == t.uid {
			t.boundary = boundary
			found = true
		}
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if !found {
		return sql.ErrNoRows
	}
	return nil
}

type fileView struct {
	URL   string `json:"url"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	MIME  string `json:"mime"`
	Voice bool   `json:"voice"`
}
type item struct {
	Sticker    string     `json:"sticker,omitempty"`
	Reactions  []reaction `json:"reactions"`
	ID         int64      `json:"id"`
	From       int64      `json:"from"`
	FromName   string     `json:"fromName,omitempty"`
	To         int64      `json:"to,omitempty"`
	GroupID    int64      `json:"groupId,omitempty"`
	Text       string     `json:"text"`
	CreatedAt  time.Time  `json:"createdAt"`
	EditedAt   *time.Time `json:"editedAt,omitempty"`
	Deleted    bool       `json:"deleted,omitempty"`
	ReplyTo    int64      `json:"replyTo,omitempty"`
	Attachment *fileView  `json:"attachment,omitempty"`
	Poll       *pollView  `json:"poll,omitempty"`
	state      *pollState
}

func (t *thread) items(ctx context.Context, tx *sql.Tx, id int64) ([]item, error) {
	q := `SELECT m.id,m.sender,u.name,`
	if t.group {
		q += "m.group_id"
	} else {
		q += "m.recipient"
	}
	q += `,m.body,m.sent,m.edited_at,m.deleted,coalesce(m.reply_to,0),m.poll,
 coalesce(f.key,''),coalesce(f.name,''),coalesce(f.size,0),coalesce(f.mime,''),coalesce(f.voice,false),coalesce(m.sticker,''),
 coalesce((SELECT json_agg(json_build_object('emoji',r.emoji,'user',json_build_object(
 'id',v.id,'name',v.name,'username',v.username)) ORDER BY r.emoji,r.account)
 FROM ` + t.reactionTable() + ` r JOIN public_profiles v ON v.id=r.account WHERE r.message_id=m.id),'[]'::json)
 FROM ` + t.table() + ` m JOIN users u ON u.id=m.sender LEFT JOIN files f ON m.file_key=f.key
 WHERE ($1::bigint=0 OR m.id=$1) AND `
	a, b := min(t.uid, t.target), max(t.uid, t.target)
	if t.group {
		q += "m.group_id=$2 AND m.id>$3"
		a, b = t.target, t.boundary
	} else {
		q += "m.a=$2 AND m.b=$3"
	}
	rows, e := tx.QueryContext(ctx, q+" ORDER BY m.id", id, a, b)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []item{}
	for rows.Next() {
		var m item
		var f fileView
		var raw, entries []byte
		if e = rows.Scan(&m.ID, &m.From, &m.FromName, &m.To, &m.Text, &m.CreatedAt, &m.EditedAt, &m.Deleted, &m.ReplyTo, &raw, &f.URL, &f.Name, &f.Size, &f.MIME, &f.Voice, &m.Sticker, &entries); e != nil {
			return nil, e
		}
		if t.group {
			m.GroupID = m.To
			m.To = 0
		}
		var reactions []rowReaction
		if e = json.Unmarshal(entries, &reactions); e != nil {
			return nil, e
		}
		m.Reactions = aggregate(reactions, t.uid)
		if m.ReplyTo <= t.boundary {
			m.ReplyTo = 0
		}
		if f.URL != "" {
			f.URL = "/api/files/" + f.URL
			m.Attachment = &f
		}
		if raw != nil {
			if e = json.Unmarshal(raw, &m.state); e != nil {
				return nil, e
			}
			m.Poll = m.state.view(t.uid)
		}
		if m.Deleted {
			m.Text = ""
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type draft struct {
	Sticker     string
	Text        string
	ReplyTo     int64
	Poll        *pollInput
	ScheduledAt *time.Time
	Choices     []int
}

func validBody(text string) bool {
	return strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= 4000 && !strings.ContainsRune(text, 0)
}
func (t *thread) insert(ctx context.Context, tx *sql.Tx, in draft, key any) (int64, error) {
	var raw any
	if in.Poll != nil {
		b, e := json.Marshal(pollState{pollInput: *in.Poll, Votes: map[string][]int{}})
		if e != nil {
			return 0, e
		}
		raw = string(b)
	}
	col := "recipient"
	if t.group {
		col = "group_id"
	}
	var id int64
	e := tx.QueryRowContext(ctx, "INSERT INTO "+t.table()+"(sender,"+col+",body,reply_to,file_key,poll,sticker) VALUES($1,$2,$3,nullif($4::bigint,0),$5,$6,nullif($7,'')) RETURNING id", t.uid, t.target, in.Text, in.ReplyTo, key, raw, in.Sticker).Scan(&id)
	return id, e
}

var refresh = map[string]string{"type": "refresh"}

func (s *server) announce(t thread, m item) {
	if m.Sticker != "" || m.Attachment != nil || m.Poll != nil || m.ReplyTo != 0 {
		s.hub.notify(refresh, t.members...)
		return
	}
	if t.group {
		s.hub.notify(groupEvent{"group_message", groupMessage{m.ID, m.GroupID, m.From, m.FromName, m.Text, m.CreatedAt}}, t.members...)
		return
	}
	s.hub.notify(dmEvent{"message", message{m.ID, m.From, m.To, m.Text, m.CreatedAt}}, t.members...)
}
func (s *server) conversation(group bool, action string) func(http.ResponseWriter, *http.Request, session) {
	return func(w http.ResponseWriter, r *http.Request, a session) {
		target, valid := groupID(w, r)
		if !valid {
			return
		}
		t := thread{uid: a.uid, target: target, group: group}
		var mid int64
		if v := r.PathValue("mid"); v != "" {
			n, e := strconv.ParseInt(v, 10, 64)
			if e != nil || n <= 0 {
				fail(w, 400, "Неверный номер сообщения")
				return
			}
			mid = n
		}
		var emoji, reactionRequest string
		if action == "toggleReaction" || action == "removeReaction" {
			var reactionIn struct{ Emoji, RequestID string }
			if !parse(w, r, &reactionIn) {
				return
			}
			emoji = reactionEmoji[reactionIn.Emoji]
			reactionRequest = reactionIn.RequestID
			if reactionRequest != "" && !requestID.MatchString(reactionRequest) {
				fail(w, 400, "Неверный ключ операции")
				return
			}
			if emoji == "" {
				fail(w, 400, "Выберите эмодзи из списка")
				return
			}
		}
		var in draft
		var up *upload
		attempted := false
		if action == "send" && strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
			up, valid = receiveFile(w, r, false)
			if !valid {
				return
			}
			defer func() {
				if !attempted {
					up.discard()
				}
			}()
			in.Text = r.FormValue("text")
			if reply := r.FormValue("replyTo"); reply != "" {
				n, e := strconv.ParseInt(reply, 10, 64)
				if e != nil || n <= 0 {
					fail(w, 400, "Неверный ответ")
					return
				}
				in.ReplyTo = n
			}
			if r.FormValue("scheduledAt") != "" {
				fail(w, 400, "Отложить можно только текст")
				return
			}
			if strings.TrimSpace(in.Text) == "" {
				in.Text = up.name
				if up.voice {
					in.Text = "Голосовое сообщение"
				}
			}
		} else if action == "send" || action == "vote" || action == "edit" || action == "reschedule" {
			if !parse(w, r, &in) {
				return
			}
		}
		if in.Sticker != "" {
			if !stickers[in.Sticker] || action != "send" || in.Poll != nil || in.Text != "" || in.ScheduledAt != nil || up != nil {
				fail(w, 400, "Выберите встроенный стикер без текста")
				return
			}
			in.Text = "Стикер"
		}
		if in.Poll != nil {
			if action != "send" || !in.Poll.valid() {
				fail(w, 400, "Проверьте вопрос и варианты")
				return
			}
			in.Text = in.Poll.Question
		}
		if (action == "send" || action == "edit" || action == "reschedule") && !validBody(in.Text) {
			fail(w, 400, "Сообщение: от 1 до 4000 символов")
			return
		}
		ctx := r.Context()
		tx, e := s.db.BeginTx(ctx, nil)
		if !check(w, e) {
			return
		}
		defer tx.Rollback()
		e = t.lock(ctx, tx)
		if errors.Is(e, sql.ErrNoRows) {
			fail(w, 403, "Переписка недоступна")
			return
		}
		if !check(w, e) {
			return
		}
		if action == "history" {
			data, err := t.items(ctx, tx, 0)
			if check(w, err) && check(w, tx.Commit()) {
				send(w, data)
			}
			return
		}
		if action == "scheduled" || action == "reschedule" || action == "cancel" || action == "send" && in.ScheduledAt != nil {
			s.schedule(w, r, tx, t, action, mid, in)
			return
		}
		if action == "send" {
			if in.ReplyTo != 0 {
				reply, err := t.items(ctx, tx, in.ReplyTo)
				if !check(w, err) {
					return
				}
				if len(reply) != 1 || reply[0].Deleted {
					fail(w, 403, "Исходное сообщение недоступно")
					return
				}
			}
			var key any
			if up != nil {
				key, e = up.save(ctx, tx, t.uid)
				if e != nil {
					storageError(w, e)
					return
				}
			}
			mid, e = t.insert(ctx, tx, in, key)
			if !check(w, e) {
				return
			}
		} else {
			data, err := t.items(ctx, tx, mid)
			if !check(w, err) {
				return
			}
			if len(data) != 1 {
				fail(w, 403, "Сообщение недоступно")
				return
			}
			m := data[0]
			if action == "listReactions" || action == "toggleReaction" || action == "removeReaction" {
				s.react(w, r, tx, t, m, action, emoji, reactionRequest)
				return
			}
			if action != "vote" && m.From != a.uid {
				fail(w, 403, "Доступно только автору")
				return
			}
			if m.Deleted {
				fail(w, 409, "Сообщение удалено")
				return
			}
			switch action {
			case "delete":
				_, e = tx.ExecContext(ctx, "DELETE FROM "+t.reactionTable()+" WHERE message_id=$1", mid)
				if !check(w, e) {
					return
				}
				_, e = tx.ExecContext(ctx, "UPDATE "+t.table()+" SET body='Сообщение удалено',deleted=true,sticker=NULL,poll=NULL,file_key=NULL,reply_to=NULL,edited_at=NULL WHERE id=$1", mid)
			case "edit":
				if m.Poll != nil || m.Attachment != nil || m.Sticker != "" {
					fail(w, 409, "Изменить можно только текст")
					return
				}
				_, e = tx.ExecContext(ctx, "UPDATE "+t.table()+" SET body=$1,edited_at=clock_timestamp() WHERE id=$2", in.Text, mid)
			case "vote", "close":
				if m.state == nil || m.state.Closed {
					fail(w, 409, "Опрос недоступен")
					return
				}
				if action == "close" {
					m.state.Closed = true
				} else if !m.state.vote(a.uid, in.Choices) {
					fail(w, 400, "Неверный выбор")
					return
				}
				b, err := json.Marshal(m.state)
				if !check(w, err) {
					return
				}
				_, e = tx.ExecContext(ctx, "UPDATE "+t.table()+" SET poll=$1 WHERE id=$2", string(b), mid)
			}
			if !check(w, e) {
				return
			}
		}
		data, e := t.items(ctx, tx, mid)
		if !check(w, e) {
			return
		}
		if len(data) != 1 {
			fail(w, 500, "Не удалось получить сообщение")
			return
		}
		attempted = true
		if !check(w, tx.Commit()) {
			return
		}
		if action == "send" {
			s.announce(t, data[0])
		} else {
			s.hub.notify(refresh, t.members...)
		}
		send(w, data[0])
	}
}
