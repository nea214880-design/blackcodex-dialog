package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/lib/pq"
)

func joinedVoice(c *voiceCall) int {
	n := 0
	for _, p := range c.Participants {
		if p.State == "joined" {
			n++
		}
	}
	return n
}

func (s *server) inviteVoice(w http.ResponseWriter, r *http.Request, c *voiceCall, uid int64, ids []int64) {
	ctx := r.Context()
	if len(ids) < 1 || len(ids) > 8 || len(c.Participants)+len(ids) > groupLimit {
		fail(w, 400, "Выберите от одного до восьми друзей")
		return
	}
	seen := map[int64]bool{}
	now := time.Now().UTC()
	for _, id := range ids {
		if id < 1 || id == uid || seen[id] || c.member(id) != nil {
			fail(w, 409, "Участник уже приглашён или присутствует в звонке")
			return
		}
		seen[id] = true
		if s.voice.leases[id].callID != 0 {
			fail(w, 409, "Один из друзей уже в звонке")
			return
		}
		allowed, e := s.voiceAllowed(ctx, uid, id, "dm")
		if !check(w, e) {
			return
		}
		if !allowed {
			fail(w, 403, "Приглашать можно только доступных друзей")
			return
		}
		blocked, e := s.voiceBlockedParticipants(ctx, id, c)
		if !check(w, e) {
			return
		}
		if blocked {
			fail(w, 403, "Приглашение недоступно")
			return
		}
		if c.Kind == "group" {
			var owner int64
			var member bool
			e = s.db.QueryRowContext(ctx, "SELECT g.owner_id,EXISTS(SELECT 1 FROM group_members m WHERE m.group_id=g.id AND m.account=$2) FROM dialog_groups g WHERE g.id=$1 AND g.archived_at IS NULL", c.Target, id).Scan(&owner, &member)
			if e == sql.ErrNoRows {
				denied(w)
				return
			}
			if !check(w, e) {
				return
			}
			if !member && owner != uid {
				fail(w, 403, "Добавлять друзей в эту группу может только владелец")
				return
			}
		}
	}
	until := now.Add(45 * time.Second)
	for _, id := range ids {
		p := voiceMember{ID: id, State: "invited", InvitedBy: uid, InviteUntil: &until}
		if !check(w, s.db.QueryRowContext(ctx, "SELECT name,username,avatar FROM public_profiles WHERE id=$1", id).Scan(&p.Name, &p.Username, &p.Avatar)) {
			return
		}
		c.Participants = append(c.Participants, p)
	}
	if !check(w, s.voiceSave(ctx, c)) {
		return
	}
	s.voiceNotify(c)
	send(w, ok)
}

func (s *server) voiceBlockedParticipants(ctx context.Context, uid int64, c *voiceCall) (bool, error) {
	ids := []int64{}
	for _, p := range c.Participants {
		if p.ID != uid && p.State == "joined" {
			ids = append(ids, p.ID)
		}
	}
	var yes bool
	e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM blocked_users WHERE (account=$1 AND target=ANY($2)) OR (target=$1 AND account=ANY($2)))", uid, pq.Array(ids)).Scan(&yes)
	return yes, e
}

func (s *server) acceptVoiceInvite(w http.ResponseWriter, r *http.Request, c *voiceCall, p *voiceMember, a session) {
	ctx := r.Context()
	uid := p.ID
	inviter := c.member(p.InvitedBy)
	if c.Status != "active" || c.Started == nil || p.InviteUntil == nil || !p.InviteUntil.After(time.Now()) ||
		inviter == nil || inviter.State != "joined" || s.voice.leases[inviter.ID].callID != c.ID {
		fail(w, 409, "Приглашение больше не действует")
		return
	}
	allowed, e := s.voiceAllowed(ctx, inviter.ID, uid, "dm")
	if !check(w, e) {
		return
	}
	blocked, e := s.voiceBlockedParticipants(ctx, uid, c)
	if !check(w, e) {
		return
	}
	if !allowed || blocked {
		fail(w, 403, "Приглашение недоступно")
		return
	}

	tx, e := s.db.BeginTx(ctx, nil)
	if !check(w, e) {
		return
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	if c.Kind == "dm" {
		// The existing pair remains in the same room and call; no DM data is copied.
		left, right := c.Caller, c.Target
		for _, id := range []int64{left, right} {
			member := c.member(id)
			if member == nil || member.State != "joined" {
				fail(w, 409, "Личный вызов уже завершён")
				return
			}
		}
		const groupTitle = "Групповой разговор"
		var g int64
		e = tx.QueryRowContext(ctx, "INSERT INTO dialog_groups(name,owner_id) VALUES($1,$2) RETURNING id", groupTitle, inviter.ID).Scan(&g)
		if !check(w, e) {
			return
		}
		for _, id := range []int64{left, right, uid} {
			if _, e = tx.ExecContext(ctx, "INSERT INTO group_members(group_id,account) VALUES($1,$2)", g, id); !check(w, e) {
				return
			}
		}
		c.OriginalDM = []int64{left, right}
		c.PromotedAt = &now
		c.Kind = "group"
		c.Target = g
		c.GroupContext = g
		c.Title = groupTitle
	} else {
		var owner int64
		e = tx.QueryRowContext(ctx, "SELECT owner_id FROM dialog_groups WHERE id=$1 AND archived_at IS NULL FOR UPDATE", c.Target).Scan(&owner)
		if errors.Is(e, sql.ErrNoRows) {
			denied(w)
			return
		}
		if !check(w, e) {
			return
		}
		var member bool
		if !check(w, tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id=$1 AND account=$2)", c.Target, uid).Scan(&member)) {
			return
		}
		if !member {
			if owner != inviter.ID {
				denied(w)
				return
			}
			var size int
			if !check(w, tx.QueryRowContext(ctx, "SELECT count(*) FROM group_members WHERE group_id=$1", c.Target).Scan(&size)) {
				return
			}
			if size >= groupLimit {
				fail(w, 409, "Группа заполнена")
				return
			}
			if !addFriend(ctx, w, tx, c.Target, owner, uid) {
				return
			}
		}
		c.GroupContext = c.Target
	}
	p.State = "joined"
	p.InvitedBy = 0
	p.InviteUntil = nil
	if !check(w, saveVoice(ctx, tx, c)) || !check(w, tx.Commit()) {
		return
	}
	s.voice.leases[uid] = voiceLease{c.ID, a.hash, a.expires, now}
	s.voiceNotify(c)
	s.refreshGroup(c.Target, c.ids())
	send(w, s.exposeVoice(ctx, *c, uid))
}

func (s *server) callHistory(w http.ResponseWriter, r *http.Request, a session) {
	ctx := r.Context()
	kind := r.URL.Query().Get("kind")
	id, e := strconv.ParseInt(r.URL.Query().Get("targetId"), 10, 64)
	if e != nil || id < 1 || (kind != "dm" && kind != "group") || (kind == "dm" && id == a.uid) {
		fail(w, 400, "Неверная переписка")
		return
	}
	before := int64(9223372036854775807)
	if x := r.URL.Query().Get("before"); x != "" {
		if before, e = strconv.ParseInt(x, 10, 64); e != nil || before < 1 {
			fail(w, 400, "Неверная граница истории")
			return
		}
	}
	s.voice.mu.Lock()
	defer s.voice.mu.Unlock()
	var query string
	if kind == "group" {
		allowed, e := s.voiceAllowed(ctx, a.uid, id, kind)
		if !check(w, e) {
			return
		}
		if !allowed {
			denied(w)
			return
		}
		query = "SELECT data FROM voice_calls WHERE closed AND data->>'kind'='group' AND (data->>'targetId')::bigint=$2 AND members @> ARRAY[$1::bigint] AND id<$3 ORDER BY id DESC LIMIT 100"
	} else {
		// Match the existing DM history permission (contacts.accepted).
		var yes bool
		e = s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM contacts WHERE a=least($1::bigint,$2::bigint) AND b=greatest($1::bigint,$2::bigint) AND accepted)", a.uid, id).Scan(&yes)
		if !check(w, e) {
			return
		}
		if !yes {
			fail(w, 403, "Переписка недоступна")
			return
		}
		query = "SELECT data FROM voice_calls WHERE (closed OR data ? 'privatePromotedAt') AND id<$3 AND ((data->>'kind'='dm' AND ((caller=$1 AND (data->>'targetId')::bigint=$2) OR (caller=$2 AND (data->>'targetId')::bigint=$1))) OR (data->'privateOriginalDM' @> jsonb_build_array($1::bigint,$2::bigint))) ORDER BY id DESC LIMIT 100"
	}
	calls, e := s.voiceRead(ctx, query, a.uid, id, before)
	if !check(w, e) {
		return
	}
	out := make([]voiceCall, 0, len(calls))
	for _, c := range calls {
		if kind == "dm" && c.Kind == "group" {
			// Project only the personal interval; no post-promotion dates, roster, id or title.
			c.Kind = "dm"
			c.Target = c.OriginalDM[1]
			c.GroupContext = 0
			c.Title = ""
			c.Ended = c.PromotedAt
			c.Status = "ended"
			filtered := make([]voiceMember, 0, 2)
			for _, p := range c.Participants {
				if p.ID == a.uid || p.ID == id {
					p.State = "left"
					filtered = append(filtered, p)
				}
			}
			c.Participants = filtered
		}
		v := s.exposeVoice(ctx, c, a.uid)
		if kind == "group" && v.Target != id {
			continue
		}
		out = append(out, v)
	}
	send(w, map[string]any{"calls": out})
}
