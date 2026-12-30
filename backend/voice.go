package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/lib/pq"
)

var requestID = regexp.MustCompile("^[a-zA-Z0-9_-]{16,80}$")

type voiceRuntime struct {
	mu           sync.Mutex
	config       map[string]string
	node, bridge string
	cleanup      map[string]bool
	leases       map[int64]voiceLease
}
type voiceLease struct {
	callID        int64
	hash          [32]byte
	expires, seen time.Time
}
type voiceMember struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Username    string     `json:"username"`
	Avatar      string     `json:"avatar"`
	State       string     `json:"state"`
	Revoked     time.Time  `json:"revoked,omitempty"`
	InvitedBy   int64      `json:"privateInvitedBy,omitempty"`
	InviteUntil *time.Time `json:"privateInviteUntil,omitempty"`
}
type voiceCall struct {
	ID              int64         `json:"id"`
	Target          int64         `json:"targetId"`
	Caller          int64         `json:"callerId"`
	Kind            string        `json:"kind"`
	Title           string        `json:"title"`
	Status          string        `json:"status"`
	State           string        `json:"state"`
	Created         time.Time     `json:"createdAt"`
	Started         *time.Time    `json:"startedAt"`
	Ended           *time.Time    `json:"endedAt"`
	Participants    []voiceMember `json:"participants"`
	CanCall         bool          `json:"canCall"`
	Room            string        `json:"room,omitempty"`
	Mode            string        `json:"mode,omitempty"`
	GroupContext    int64         `json:"groupContextId,omitempty"`
	OriginalDM      []int64       `json:"privateOriginalDM,omitempty"`
	PromotedAt      *time.Time    `json:"privatePromotedAt,omitempty"`
	DurationSeconds *int64        `json:"durationSeconds,omitempty"`
	AcceptedAt      *time.Time    `json:"acceptedAt,omitempty"`
	CanInvite       bool          `json:"canInvite,omitempty"`
	InviteOnly      bool          `json:"inviteOnly,omitempty"`
	InviterID       int64         `json:"inviterId,omitempty"`
}

func safeVoiceURL(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "ws" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return ""
	}
	host, port, e := net.SplitHostPort(u.Host)
	n, err := strconv.Atoi(port)
	if e != nil || err != nil || n < 1 || n > 65535 || (host != "127.0.0.1" && host != "::1") {
		return ""
	}
	return "ws://" + net.JoinHostPort(host, strconv.Itoa(n))
}
func (s *server) voiceBoot() error {
	v := &s.voice
	v.leases = make(map[int64]voiceLease)
	v.cleanup = make(map[string]bool)
	if raw := os.Getenv("DIALOG_LK_URL"); raw != "" {
		if safeVoiceURL(raw) == "" {
			return errors.New("LiveKit URL must be a loopback WS origin")
		}
		v.node, v.bridge = os.Getenv("DIALOG_LK_NODE"), os.Getenv("DIALOG_LK_BRIDGE")
		k, sec := os.Getenv("DIALOG_LK_KEY"), os.Getenv("DIALOG_LK_SECRET")
		if !filepath.IsAbs(v.node) || !filepath.IsAbs(v.bridge) || k == "" || len(sec) < 32 {
			return errors.New("incomplete private SDK settings")
		}
		v.config = map[string]string{"url": safeVoiceURL(raw), "key": k, "secret": sec}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	calls, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE NOT closed ORDER BY id")
	if e != nil {
		return e
	}
	for _, c := range calls {
		s.markVoiceClosed(&c, "ended")
		if e = s.voiceSave(ctx, &c); e != nil {
			return e
		}
		if v.config != nil {
			v.cleanup[c.Room] = true
		}
	}
	go func() {
		ticks := time.NewTicker(2 * time.Second)
		defer ticks.Stop()
		for range ticks.C {
			s.voice.mu.Lock()
			s.sweepVoice()
			s.voice.mu.Unlock()
		}
	}()
	return nil
}
func (s *server) lk(ctx context.Context, action, room string, uid int64) (map[string]any, error) {
	v := &s.voice
	if v.config == nil {
		return nil, errors.New("LiveKit not configured")
	}
	ctx, cancel := context.WithTimeout(ctx, 2400*time.Millisecond)
	defer cancel()
	input := map[string]string{"action": action, "room": room, "identity": strconv.FormatInt(uid, 10)}
	for k, y := range v.config {
		input[k] = y
	}
	raw, _ := json.Marshal(input)
	cmd := exec.CommandContext(ctx, v.node, v.bridge)
	// Do not leak inherited DB/session configuration or network proxies.
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "NO_PROXY=*"}
	cmd.Stdin = bytes.NewReader(raw)
	b, e := cmd.Output()
	if e != nil {
		return nil, errors.New("LiveKit request failed")
	}
	var out map[string]any
	e = json.Unmarshal(b, &out)
	return out, e
}
func (s *server) voiceRead(ctx context.Context, q string, args ...any) ([]voiceCall, error) {
	rows, e := s.db.QueryContext(ctx, q, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var calls []voiceCall
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		var c voiceCall
		if e = json.Unmarshal(raw, &c); e != nil {
			return nil, e
		}
		calls = append(calls, c)
	}
	return calls, rows.Err()
}
func (c *voiceCall) member(uid int64) *voiceMember {
	for i := range c.Participants {
		if c.Participants[i].ID == uid {
			return &c.Participants[i]
		}
	}
	return nil
}
func (c voiceCall) ids() []int64 {
	ids := make([]int64, 0, len(c.Participants))
	for _, p := range c.Participants {
		ids = append(ids, p.ID)
	}
	return ids
}

type voiceWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (s *server) voiceSave(ctx context.Context, c *voiceCall) error {
	return saveVoice(ctx, s.db, c)
}
func saveVoice(ctx context.Context, q voiceWriter, c *voiceCall) error {
	data, e := json.Marshal(c)
	if e != nil {
		return e
	}
	_, e = q.ExecContext(ctx, "UPDATE voice_calls SET data=$2, members=$3,closed=$4 WHERE id=$1", c.ID, string(data), pq.Array(c.ids()), c.Ended != nil)
	return e
}
func (s *server) voiceNotify(c *voiceCall) { s.hub.notify(refresh, c.ids()...) }
func (s *server) voiceAllowed(ctx context.Context, uid, target int64, kind string) (bool, error) {
	var yes bool
	query := "SELECT EXISTS(SELECT 1 FROM contacts WHERE a=least($1::bigint,$2::bigint) AND b=greatest($1::bigint,$2::bigint) AND accepted AND NOT inactive) AND NOT EXISTS(SELECT 1 FROM blocked_users WHERE (account=$1 AND target=$2) OR (account=$2 AND target=$1))"
	if kind == "group" {
		query = "SELECT EXISTS(SELECT 1 FROM group_members m JOIN dialog_groups g ON g.id=m.group_id WHERE m.account=$1 AND m.group_id=$2 AND g.archived_at IS NULL)"
	}
	e := s.db.QueryRowContext(ctx, query, uid, target).Scan(&yes)
	return yes, e
}
func (c voiceCall) targetFor(uid int64) int64 {
	if c.Kind == "dm" && uid != c.Caller {
		return c.Caller
	}
	return c.Target
}
func (s *server) exposeVoice(ctx context.Context, c voiceCall, uid int64) voiceCall {
	own := c.member(uid)
	pending := own != nil && own.InvitedBy != 0 && own.State == "invited"
	privateInvite := own != nil && own.InvitedBy != 0 && own.State != "joined" && own.State != "left"
	inviter := int64(0)
	if own != nil {
		c.State = own.State
		inviter = own.InvitedBy
	}
	original := c.Kind
	if original == "group" && c.PromotedAt != nil {
		// Do not expose the start/duration of the preceding private conversation
		// through a group event. The media room and stable call ID are unchanged.
		c.Created = *c.PromotedAt
		c.Started = c.PromotedAt
	}
	c.Room = ""
	c.Target = c.targetFor(uid)
	c.CanCall, _ = s.voiceAllowed(ctx, uid, c.Target, c.Kind)
	if own != nil && !pending && own.State == "joined" && c.Status == "active" && c.Started != nil {
		c.CanInvite = original == "dm"
		if original == "group" {
			var owner int64
			if s.db.QueryRowContext(ctx, "SELECT owner_id FROM dialog_groups WHERE id=$1 AND archived_at IS NULL", c.Target).Scan(&owner) == nil {
				c.CanInvite = owner == uid
			}
		}
	}

	if c.Kind == "dm" {
		if p := c.member(c.Target); p != nil {
			c.Title = p.Name
		}
	}
	if c.Started != nil && (c.Mode != "" || original == "dm") {
		c.AcceptedAt = c.Started
	}
	if c.Started != nil && c.Ended != nil && (c.Mode != "" || original == "dm") {
		sec := int64(c.Ended.Sub(*c.Started) / time.Second)
		if sec >= 0 {
			c.DurationSeconds = &sec
		}
	}
	if c.Mode == "" {
		c.Mode = "voice"
	}
	exposed := make([]voiceMember, 0, len(c.Participants))
	for _, p := range c.Participants {
		if privateInvite && p.ID != uid && p.ID != inviter {
			continue
		}
		if original == "dm" && p.InvitedBy != 0 && p.ID != uid {
			continue
		}
		p.InvitedBy = 0
		p.InviteUntil = nil
		p.Revoked = time.Time{}
		exposed = append(exposed, p)
	}
	c.Participants = exposed
	if privateInvite {
		c.Kind = "group"
		c.Target = 0
		c.GroupContext = 0
		c.Title = "Групповой вызов"
		c.Started = nil
		c.AcceptedAt = nil
		c.DurationSeconds = nil
		c.CanCall = pending
		c.InviteOnly = true
		c.InviterID = inviter
		c.Caller = inviter
		if own != nil && own.InviteUntil != nil {
			c.Created = own.InviteUntil.Add(-45 * time.Second)
		}
	}
	c.OriginalDM = nil
	c.PromotedAt = nil
	return c
}
func (s *server) callList(w http.ResponseWriter, r *http.Request, a session) {
	ctx := r.Context()
	s.voice.mu.Lock()
	defer s.voice.mu.Unlock()
	calls, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE members @> ARRAY[$1::bigint] ORDER BY closed,id DESC LIMIT 300", a.uid)
	if !check(w, e) {
		return
	}
	out := make([]voiceCall, 0, len(calls))
	for _, c := range calls {
		v := s.exposeVoice(ctx, c, a.uid)
		if v.Kind == "group" && !v.CanCall {
			continue
		}
		out = append(out, v)
	}
	send(w, map[string]any{"calls": out})
}
func (s *server) voicePeople(ctx context.Context, c *voiceCall) error {
	uid := c.Caller
	target := c.Target
	q := "SELECT id,name,username,avatar FROM public_profiles WHERE id IN ($1,$2) ORDER BY id"
	if c.Kind == "group" {
		if e := s.db.QueryRowContext(ctx, "SELECT name FROM dialog_groups WHERE id=$1 AND archived_at IS NULL", target).Scan(&c.Title); e != nil {
			return e
		}
		q = "SELECT u.id,u.name,u.username,u.avatar FROM public_profiles u JOIN group_members m ON m.account=u.id WHERE m.group_id=$2 AND ($1::bigint>0) ORDER BY u.id"
	}
	rows, e := s.db.QueryContext(ctx, q, uid, target)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var p voiceMember
		if e = rows.Scan(&p.ID, &p.Name, &p.Username, &p.Avatar); e != nil {
			return e
		}
		p.State = "invited"
		if p.ID == uid {
			p.State = "joined"
		}
		c.Participants = append(c.Participants, p)
	}
	return rows.Err()
}
func (s *server) markVoiceClosed(c *voiceCall, status string) {
	t := time.Now().UTC()
	c.Ended = &t
	c.Status = status
	for i := range c.Participants {
		p := &c.Participants[i]
		switch p.State {
		case "invited":
			p.State = "missed"
		case "joined":
			p.State = "left"
		}
		if s.voice.leases[p.ID].callID == c.ID {
			delete(s.voice.leases, p.ID)
		}
	}
}
func (s *server) closeVoice(ctx context.Context, c *voiceCall, status string) error {
	s.markVoiceClosed(c, status)
	if e := s.voiceSave(ctx, c); e != nil {
		return e
	}
	s.voiceNotify(c)
	if _, e := s.lk(ctx, "delete", c.Room, 0); e != nil {
		s.voice.cleanup[c.Room] = true
		return e
	}
	return nil
}
func (s *server) dropVoice(ctx context.Context, c *voiceCall, p *voiceMember) error {
	remaining := 0
	for _, v := range c.Participants {
		if v.ID != p.ID && v.State == "joined" {
			remaining++
		}
	}
	if c.Kind == "dm" || remaining == 0 {
		status := "ended"
		if c.Status == "ringing" || c.Started == nil {
			status = "cancelled"
		}
		return s.closeVoice(ctx, c, status)
	}
	if s.voice.leases[p.ID].callID == c.ID {
		delete(s.voice.leases, p.ID)
	}
	p.State = "left"
	p.Revoked = time.Now().UTC()
	if e := s.voiceSave(ctx, c); e != nil {
		return e
	}
	s.voiceNotify(c)
	if _, e := s.lk(ctx, "remove", c.Room, p.ID); e != nil {
		// Fail closed rather than let a revoked participant stay in a continuing room.
		return s.closeVoice(ctx, c, "ended")
	}
	return nil
}
func (s *server) voiceBlocked(ctx context.Context, uid int64, c *voiceCall) (bool, error) {
	if c.Kind == "dm" {
		return false, nil
	}
	return s.voiceBlockedParticipants(ctx, uid, c)
}
func (s *server) sweepVoice() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	calls, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE NOT closed ORDER BY id")
	if e != nil {
		log.Print("voice sweep: database unavailable")
		return
	}
	for i := range calls {
		c := &calls[i]
		if (c.Status == "ringing" || c.Started == nil) && time.Since(c.Created) > 45*time.Second {
			_ = s.closeVoice(ctx, c, "missed")
			continue
		}
		expired := false
		for j := range c.Participants {
			p := &c.Participants[j]
			if p.State == "invited" && p.InviteUntil != nil && !p.InviteUntil.After(time.Now()) {
				p.State = "missed"
				expired = true
			}
		}
		if expired && s.voiceSave(ctx, c) == nil {
			s.voiceNotify(c)
		}
		for j := range c.Participants {
			p := &c.Participants[j]
			if p.State != "joined" || c.Ended != nil {
				continue
			}
			old := s.voice.leases[p.ID]
			var sessionLive bool
			er := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sessions WHERE digest=$1 AND account=$2 AND expires>now())", old.hash[:], p.ID).Scan(&sessionLive)
			allowed, err := s.voiceAllowed(ctx, p.ID, c.targetFor(p.ID), c.Kind)
			blocked, berr := s.voiceBlocked(ctx, p.ID, c)
			if er != nil || err != nil || berr != nil {
				continue
			}
			if old.callID != c.ID || time.Since(old.seen) > 65*time.Second || !sessionLive || !allowed || blocked {
				_ = s.dropVoice(ctx, c, p)
			}
		}
	}
	for room := range s.voice.cleanup {
		if _, e := s.lk(ctx, "delete", room, 0); e == nil {
			delete(s.voice.cleanup, room)
		}
		break
	}
}

func voiceUnavailable(w http.ResponseWriter) {
	fail(w, 503, "Служба голосовой связи недоступна")
}
func (s *server) callAction(w http.ResponseWriter, r *http.Request, a session) {
	ctx := r.Context()
	var in struct {
		Kind      string
		TargetID  int64
		RequestID string
		Mode      string
		UserIDs   []int64
	}
	if !parse(w, r, &in) {
		return
	}
	s.voice.mu.Lock()
	defer s.voice.mu.Unlock()
	var live bool
	if !check(w, s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sessions WHERE digest=$1 AND account=$2 AND expires>now())", a.hash[:], a.uid).Scan(&live)) {
		return
	}
	if !live {
		fail(w, 401, "Войдите в аккаунт")
		return
	}
	if r.PathValue("action") == "" {
		if len(in.UserIDs) != 0 {
			fail(w, 400, "Некорректные данные")
			return
		}
		s.voiceStart(w, r, a, in.Kind, in.TargetID, in.RequestID, in.Mode)
		return
	}
	id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil || id < 1 {
		fail(w, 400, "Неверный номер звонка")
		return
	}
	action := r.PathValue("action")
	if in.Kind != "" || in.TargetID != 0 || in.RequestID != "" || in.Mode != "" || (action != "invite" && len(in.UserIDs) != 0) {
		fail(w, 400, "Некорректные данные")
		return
	}
	calls, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE id=$1 AND members @> ARRAY[$2::bigint]", id, a.uid)
	if !check(w, e) {
		return
	}
	if len(calls) != 1 {
		fail(w, 403, "Звонок недоступен")
		return
	}
	c := &calls[0]
	p := c.member(a.uid)
	allowed, e := s.voiceAllowed(ctx, a.uid, c.targetFor(a.uid), c.Kind)
	if !check(w, e) {
		return
	}
	pending := p != nil && p.State == "invited" && p.InvitedBy != 0
	if ((!allowed || pending) && !(pending && (action == "join" || action == "decline"))) || p == nil {
		fail(w, 403, "Звонок недоступен")
		return
	}
	if c.Ended != nil {
		if action == "leave" || action == "decline" {
			send(w, ok)
			return
		}
		fail(w, 409, "Звонок завершён")
		return
	}
	lease := s.voice.leases[a.uid]
	owns := lease.callID == id && lease.hash == a.hash
	switch action {
	case "invite":
		if !owns || p.State != "joined" || c.Status != "active" || c.Started == nil {
			fail(w, 403, "Приглашение доступно участнику активного разговора")
			return
		}
		s.inviteVoice(w, r, c, a.uid, in.UserIDs)
		return
	case "heartbeat", "token":
		if p.State != "joined" || !owns {
			fail(w, 403, "Сначала войдите в звонок")
			return
		}
		blocked, err := s.voiceBlocked(ctx, a.uid, c)
		if !check(w, err) {
			return
		}
		if blocked {
			fail(w, 403, "Звонок недоступен")
			return
		}
		lease.seen = time.Now()
		s.voice.leases[a.uid] = lease
		if action == "token" {
			if c.Status != "active" || c.Started == nil {
				fail(w, 409, "Дождитесь принятия звонка")
				return
			}
			out, err := s.lk(ctx, "token", c.Room, a.uid)
			if err != nil {
				voiceUnavailable(w)
				return
			}
			// r.Host was validated by guard; never publish the private WSL port.
			out["url"] = websocketOrigin(r) + rtcPrefix
			send(w, out)
			return
		}
	case "join":
		if p.State == "joined" && owns {
			send(w, ok)
			return
		}
		if lease.callID != 0 {
			fail(w, 409, "Вы уже в другом звонке")
			return
		}
		if c.Kind == "dm" && p.State != "invited" {
			fail(w, 409, "Вызов уже обработан")
			return
		}
		if pending {
			s.acceptVoiceInvite(w, r, c, p, a)
			return
		}
		if time.Since(p.Revoked) < 3*time.Second {
			fail(w, 409, "Повторите вход через несколько секунд")
			return
		}
		blocked, err := s.voiceBlocked(ctx, a.uid, c)
		if !check(w, err) {
			return
		}
		if blocked {
			fail(w, 403, "Звонок недоступен")
			return
		}
		p.State = "joined"
		if c.Status == "ringing" {
			c.Status = "active"
		}
		if c.Started == nil && joinedVoice(c) >= 2 {
			now := time.Now().UTC()
			c.Started = &now
		}
		if !check(w, s.voiceSave(ctx, c)) {
			return
		}
		s.voice.leases[a.uid] = voiceLease{id, a.hash, a.expires, time.Now()}
		s.voiceNotify(c)
	case "decline":
		if p.State != "invited" {
			fail(w, 409, "Вызов уже обработан")
			return
		}
		p.State = "declined"
		if c.Kind == "dm" && !pending {
			if s.closeVoice(ctx, c, "declined") != nil {
				voiceUnavailable(w)
				return
			}
		} else if check(w, s.voiceSave(ctx, c)) {
			s.voiceNotify(c)
		} else {
			return
		}
	case "leave":
		if !owns || p.State != "joined" {
			fail(w, 403, "Звонок недоступен")
			return
		}
		if s.dropVoice(ctx, c, p) != nil {
			voiceUnavailable(w)
			return
		}
	default:
		fail(w, 404, "Неизвестное действие")
		return
	}
	send(w, ok)
}
func (s *server) voiceStart(w http.ResponseWriter, r *http.Request, a session, kind string, target int64, request, mode string) {
	ctx := r.Context()
	if mode == "" {
		mode = "voice"
	}
	if (mode != "voice" && mode != "video") || (kind != "dm" && kind != "group") || target < 1 || (kind == "dm" && target == a.uid) || !requestID.MatchString(request) {
		fail(w, 400, "Некорректный запрос звонка")
		return
	}
	allowed, e := s.voiceAllowed(ctx, a.uid, target, kind)
	if !check(w, e) {
		return
	}
	if !allowed {
		fail(w, 403, "Звонок недоступен")
		return
	}
	found, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE caller=$1 AND request_id=$2", a.uid, request)
	if !check(w, e) {
		return
	}
	if len(found) > 0 {
		c := found[0]
		same := c.Kind == kind && c.Target == target
		if kind == "dm" && len(c.OriginalDM) == 2 && c.OriginalDM[0] == a.uid && c.OriginalDM[1] == target {
			same = true
		}
		if !same || (c.Mode != "" && c.Mode != mode) || (c.Mode == "" && mode != "voice") {
			fail(w, 409, "Ключ вызова уже занят")
			return
		}
		send(w, s.exposeVoice(ctx, c, a.uid))
		return
	}
	if s.voice.leases[a.uid].callID != 0 {
		fail(w, 409, "Вы уже в звонке")
		return
	}
	active, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE NOT closed")
	if !check(w, e) {
		return
	}
	for _, c := range active {
		if kind == "group" && c.Kind == kind && c.Target == target {
			fail(w, 409, "В группе уже идёт звонок")
			return
		}
		if c.Kind == "dm" && c.Status == "ringing" && (c.Caller == a.uid || c.Target == a.uid) {
			fail(w, 409, "Сначала ответьте на входящий звонок")
			return
		}
	}
	var count int
	if !check(w, s.db.QueryRowContext(ctx, "SELECT count(*) FROM voice_calls WHERE caller=$1 AND created>now()-interval '1 minute'", a.uid).Scan(&count)) {
		return
	}
	if count >= 12 {
		fail(w, 429, "Слишком много вызовов. Повторите через минуту")
		return
	}
	if len(active) >= 16 {
		fail(w, 429, "Слишком много одновременных звонков")
		return
	}
	if s.voice.config == nil {
		voiceUnavailable(w)
		return
	}
	now := time.Now().UTC()
	c := voiceCall{Kind: kind, Mode: mode, Target: target, Caller: a.uid, Created: now, Status: "ringing", Room: "dialog-" + token()}
	if kind == "group" {
		c.Status = "active"
	}
	if !check(w, s.voicePeople(ctx, &c)) {
		return
	}
	if c.member(a.uid) == nil || (kind == "dm" && c.member(target) == nil) {
		fail(w, 403, "Звонок недоступен")
		return
	}
	if kind == "dm" {
		busy := s.voice.leases[target].callID != 0
		for _, held := range active {
			if held.Kind == "dm" && held.Status == "ringing" && (held.Caller == target || held.Target == target) {
				busy = true
			}
		}
		if busy {
			s.markVoiceClosed(&c, "busy")
		}
	}
	if c.Ended == nil {
		if _, e = s.lk(ctx, "create", c.Room, 0); e != nil {
			s.voice.cleanup[c.Room] = true
			voiceUnavailable(w)
			return
		}
	}
	if e = s.db.QueryRowContext(ctx, "SELECT nextval(pg_get_serial_sequence('voice_calls','id'))").Scan(&c.ID); e == nil {
		var raw []byte
		raw, e = json.Marshal(&c)
		if e == nil {
			_, e = s.db.ExecContext(ctx, "INSERT INTO voice_calls(id,caller,request_id,created,data,members,closed) VALUES($1,$2,$3,$4,$5,$6,$7)", c.ID, a.uid, request, c.Created, string(raw), pq.Array(c.ids()), c.Ended != nil)
		}
	}
	if e != nil {
		if c.Ended == nil {
			s.voice.cleanup[c.Room] = true
		}
		check(w, e)
		return
	}
	if c.Ended == nil {
		s.voice.leases[a.uid] = voiceLease{c.ID, a.hash, a.expires, time.Now()}
	}
	s.voiceNotify(&c)
	send(w, s.exposeVoice(ctx, c, a.uid))
}

// These callbacks run synchronously under the same lock as issuance and joining.
// A failed participant revoke forces deletion of the whole call; failed deletion
// remains queued, and the DB state immediately denies any new token.
func (s *server) groupVoiceChanged(ctx context.Context, id, uid int64, action string) {
	calls, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE NOT closed AND data->>'kind'='group' AND (data->>'targetId')::bigint=$1", id)
	if e != nil {
		return
	}
	for _, c := range calls {
		p := c.member(uid)
		if action == "add" && p == nil {
			p := voiceMember{ID: uid, State: "invited"}
			if e = s.db.QueryRowContext(ctx, "SELECT name,username,avatar FROM public_profiles WHERE id=$1", uid).Scan(&p.Name, &p.Username, &p.Avatar); e == nil {
				c.Participants = append(c.Participants, p)
				if s.voiceSave(ctx, &c) == nil {
					s.voiceNotify(&c)
				}
			}
			continue
		}
		if action != "add" && p != nil && p.State == "joined" {
			_ = s.dropVoice(ctx, &c, p)
		}
	}
}
func (s *server) friendVoiceChanged(ctx context.Context, uid, peer int64, block bool) {
	calls, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE NOT closed AND members @> ARRAY[$1::bigint,$2::bigint]", uid, peer)
	if e != nil {
		return
	}
	for _, c := range calls {
		a, b := c.member(uid), c.member(peer)
		if c.Kind == "dm" && ((c.Caller == uid && c.Target == peer) || (c.Caller == peer && c.Target == uid)) {
			_ = s.closeVoice(ctx, &c, "ended")
			continue
		}
		if a == nil || b == nil {
			continue
		}
		changed := false
		if a.State == "invited" && a.InvitedBy != 0 && (block || a.InvitedBy == peer) {
			a.State = "missed"
			a.InviteUntil = nil
			changed = true
		}
		if b.State == "invited" && b.InvitedBy != 0 && (block || b.InvitedBy == uid) {
			b.State = "missed"
			b.InviteUntil = nil
			changed = true
		}
		if changed && s.voiceSave(ctx, &c) == nil {
			s.voiceNotify(&c)
		}
		if block && a.State == "joined" && b.State == "joined" {
			_ = s.dropVoice(ctx, &c, a)
		}
	}
}
func (s *server) logoutVoice(ctx context.Context, a session) {
	l := s.voice.leases[a.uid]
	if l.callID == 0 || l.hash != a.hash {
		return
	}
	calls, e := s.voiceRead(ctx, "SELECT data FROM voice_calls WHERE NOT closed AND id=$1", l.callID)
	if e != nil || len(calls) != 1 {
		return
	}
	c := &calls[0]
	if p := c.member(a.uid); p != nil {
		_ = s.dropVoice(ctx, c, p)
	}
}
