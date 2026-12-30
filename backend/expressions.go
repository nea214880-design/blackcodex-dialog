package main

import (
	"database/sql"
	"strconv"

	"net/http"
	"strings"
)

var stickers = map[string]bool{
	"line-hello": true, "line-love": true, "line-laugh": true, "line-wow": true,
	"line-ok": true, "line-sad": true, "line-party": true, "line-thanks": true,
	"line-sleep": true, "line-think": true, "line-yes": true, "line-no": true,
	"line-ravenup": true, "line-ravenlove": true, "line-ravenangry": true, "line-ravensad": true,
	"line-raventhink": true, "line-ravencool": true, "line-ravenlaugh": true, "line-ravenshock": true,
	"line-ravensleep": true, "line-ravengift": true, "line-raventree": true, "line-raventoast": true,
}

// Fixed first-party picker catalogue; arbitrary Unicode text still works in messages.
const emojiSet = "😀 😃 😄 😁 😆 😅 😂 🤣 🙂 🙃 😉 😊 😇 🥰 😍 😘 😋 😛 🤪 🤔 🤨 🧐 😎 🥳 🤩 🥺 😐 😏 🙄 😬 😮 😱 😢 😭 😡 🤯 😴 🥱 🤒 🤧 🤫 🤭 🫠 🫡 👍 👎 👏 🙌 🙏 🤝 👋 👌 ✌️ 🤞 💪 🤘 ✋ ✍️ 👀 🙋 🤷 🤦 🧑‍💻 👩‍💻 👨‍💻 👨‍👩‍👧‍👦 👍🏻 👍🏼 👍🏽 👍🏾 👍🏿 ❤️ 🧡 💛 💚 💙 💜 🖤 🤍 💔 ❤️‍🔥 💕 💯 🔥 ✨ ⭐ 💥 ✅ ❌ ❓ ❗ ⚠️ 💤 🎉 🎁 🎂 🎈 🏆 🇷🇺 🇰🇿 🇦🇲 🇧🇾 🐱 🐶 🐭 🐹 🐰 🦊 🐻 🐼 🐸 🐧 🐵 🙈 🐣 🦉 🐺 🐝 🦋 🐙 🐟 🦄 🌹 🌻 🌲 🌱 ☀️ 🌙 🌈 ⚡ ❄️ ☔ 🌊 🌍 ☕ 🍵 🥛 🍎 🍌 🍉 🍓 🍕 🍔 🍟 🍿 🍣 🍜 🍰 🍪 🍫 🚀 🚗 ✈️ 🚂 🚲 🏠 🎮 🎧 🎤 🎵 🎬 📷 📱 💻 ⌨️ 🤖 💡 📌 📎 📚 📝 📅 ⏰ 📞 ✉️ 🔔 🔒 🔑 🔍 🛠️ ⚽ 🎯"

var reactionEmoji = func() map[string]string {
	result := map[string]string{}
	for _, v := range strings.Fields(emojiSet) {
		result[v] = v
		result[strings.ReplaceAll(v, "\ufe0f", "")] = v
	}
	return result
}()

type reactor struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
}
type reaction struct {
	Emoji string    `json:"emoji"`
	Count int       `json:"count"`
	Mine  bool      `json:"mine"`
	Users []reactor `json:"users"`
}
type rowReaction struct {
	Reactor reactor `json:"user"`
	Emoji   string  `json:"emoji"`
}

func aggregate(v []rowReaction, uid int64) []reaction {
	indexes := map[string]int{}
	out := []reaction{}
	for _, r := range v {
		i, exists := indexes[r.Emoji]
		if !exists {
			i = len(out)
			indexes[r.Emoji] = i
			out = append(out, reaction{Emoji: r.Emoji})
		}
		out[i].Count++
		out[i].Mine = out[i].Mine || r.Reactor.ID == uid
		out[i].Users = append(out[i].Users, r.Reactor)
	}
	return out
}
func (t *thread) reactionTable() string {
	if t.group {
		return "group_reactions"
	}
	return "dm_reactions"
}

// Called only while t.lock is held and after t.items has checked this exact
// conversation, message ID, and the requester's join boundary.
func (s *server) react(w http.ResponseWriter, r *http.Request, tx *sql.Tx, t thread, m item, action, emoji, request string) {
	if m.Deleted {
		fail(w, 409, "Сообщение удалено")
		return
	}
	if action == "listReactions" {
		if check(w, tx.Commit()) {
			send(w, m.Reactions)
		}
		return
	}
	ctx := r.Context()
	if request != "" {
		// Serialize the optional replay key per account without locking a user row
		// (multiple chat transactions may already hold FK locks on that row).
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(71,hashtext($1))", strconv.FormatInt(t.uid, 10)); !check(w, err) {
			return
		}
		var same bool
		err := tx.QueryRowContext(ctx, "SELECT (is_group=$3 AND message_id=$4 AND emoji=$5 AND action=$6) FROM reaction_requests WHERE account=$1 AND key=$2", t.uid, request, t.group, m.ID, emoji, action).Scan(&same)
		if err == nil {
			if !same {
				fail(w, 409, "Ключ операции уже использован")
				return
			}
			if check(w, tx.Commit()) {
				send(w, m.Reactions)
			}
			return
		}
		if err != sql.ErrNoRows {
			check(w, err)
			return
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM reaction_requests WHERE account=$1 AND (made<now()-interval '1 hour' OR key IN (SELECT key FROM reaction_requests WHERE account=$1 ORDER BY made DESC,key OFFSET 127))", t.uid); !check(w, err) {
			return
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO reaction_requests(account,key,is_group,message_id,emoji,action) VALUES($1,$2,$3,$4,$5,$6)", t.uid, request, t.group, m.ID, emoji, action); !check(w, err) {
			return
		}
	}
	res, e := tx.ExecContext(ctx, "DELETE FROM "+t.reactionTable()+" WHERE message_id=$1 AND account=$2 AND emoji=$3", m.ID, t.uid, emoji)
	if !check(w, e) {
		return
	}
	n, e := res.RowsAffected()
	if !check(w, e) {
		return
	}
	if n == 0 && action == "toggleReaction" {
		_, e = tx.ExecContext(ctx, "INSERT INTO "+t.reactionTable()+"(message_id,account,emoji) VALUES($1,$2,$3) ON CONFLICT(message_id,account) DO UPDATE SET emoji=EXCLUDED.emoji", m.ID, t.uid, emoji)
		if !check(w, e) {
			return
		}
	}
	data, e := t.items(ctx, tx, m.ID)
	if !check(w, e) {
		return
	}
	if len(data) != 1 {
		fail(w, 403, "Сообщение недоступно")
		return
	}
	ids := t.members
	if t.group {
		rows, err := tx.QueryContext(ctx, "SELECT account FROM group_members WHERE group_id=$1 AND joined_after<$2", t.target, m.ID)
		if !check(w, err) {
			return
		}
		defer rows.Close()
		ids = nil
		for rows.Next() {
			var account int64
			if !check(w, rows.Scan(&account)) {
				return
			}
			ids = append(ids, account)
		}
		if !check(w, rows.Err()) {
			return
		}
	}
	if !check(w, tx.Commit()) {
		return
	}
	if n != 0 || action == "toggleReaction" {
		s.hub.notify(refresh, ids...)
	}
	send(w, data[0].Reactions)
}
