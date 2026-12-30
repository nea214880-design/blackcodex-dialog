package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Single-process fan-out. A slow socket is closed, not allowed to delay
// sender commits. Clients reconcile against PostgreSQL on reconnect.
type socket struct {
	session
	conn *websocket.Conn
	out  chan any
}
type hub struct {
	mu       sync.Mutex
	clients  map[*socket]bool
	reserved map[int64]int
	total    int
	opened   uint64
}

func (h *hub) reserve(uid int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.total >= 256 || h.reserved[uid] >= 12 {
		return false
	}
	if h.reserved == nil {
		h.reserved = make(map[int64]int)
	}
	h.reserved[uid]++
	h.total++
	return true
}
func (h *hub) release(uid int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reserved[uid]--
	if h.reserved[uid] == 0 {
		delete(h.reserved, uid)
	}
	h.total--
}
func (h *hub) add(c *socket) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients == nil {
		h.clients = make(map[*socket]bool)
	}
	h.clients[c] = true
	h.opened++
}
func (h *hub) remove(c *socket) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, c)
	c.conn.Close()
}
func (h *hub) revoke(hash [32]byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		if c.hash == hash {
			delete(h.clients, c)
			c.conn.Close()
		}
	}
}
func (h *hub) notify(v any, ids ...int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		for _, id := range ids {
			if c.uid == id {
				select {
				case c.out <- v:
				default:
					delete(h.clients, c)
					c.conn.Close()
				}
				break
			}
		}
	}
}
func (s *server) ws(w http.ResponseWriter, r *http.Request, a session) {
	if !s.hub.reserve(a.uid) {
		w.Header().Set("Retry-After", "5")
		fail(w, 429, "Слишком много открытых соединений")
		return
	}
	defer s.hub.release(a.uid)
	up := websocket.Upgrader{CheckOrigin: sameOrigin, HandshakeTimeout: 5 * time.Second}
	conn, e := up.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	c := &socket{session: a, conn: conn, out: make(chan any, 64)}
	s.hub.add(c)
	defer s.hub.remove(c)
	// Revalidate after joining to close the race with a concurrent logout.
	var live bool
	if s.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM sessions WHERE digest=$1 AND expires>now())", a.hash[:]).Scan(&live) != nil || !live {
		return
	}
	conn.SetReadLimit(1024)
	conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(60 * time.Second)) })
	done := make(chan struct{})
	go func() { defer close(done); _, _, _ = conn.ReadMessage() }() // server push only
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	expiry := time.NewTimer(time.Until(a.expires))
	defer expiry.Stop()
	for {
		select {
		case <-done:
			return
		case <-expiry.C:
			return
		case <-ping.C:
			if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
				return
			}
		case event := <-c.out:
			if !time.Now().Before(a.expires) {
				return
			}
			if ev, isDM := event.(dmEvent); isDM {
				if !s.writeDM(c, ev) {
					return
				}
				continue
			}
			if ev, isGroup := event.(groupEvent); isGroup {
				if !s.writeGroup(c, ev) {
					return
				}
				continue
			}
			conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if conn.WriteJSON(event) != nil {
				return
			}
		}
	}
}

// Re-check queued data at the writer, not merely when it was enqueued.
// DELETE conflicts with FOR KEY SHARE until the socket write finishes.
// A subsequent rejoin cannot release stale frames: joined_after >= old ID.
// Errors close the socket; reconnect re-fetches only current visible history.
func (s *server) writeGroup(c *socket, ev groupEvent) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false
	}
	defer tx.Rollback()
	var granted int
	e = tx.QueryRowContext(ctx, `SELECT 1 FROM group_members m
 WHERE m.group_id=$1 AND m.account=$2 AND m.joined_after<$3 AND EXISTS(SELECT 1 FROM group_messages z WHERE z.group_id=$1 AND z.id=$3 AND NOT z.deleted AND z.edited_at IS NULL)
 AND EXISTS(SELECT 1 FROM sessions WHERE digest=$4 AND account=$2 AND expires>now())
 FOR KEY SHARE OF m`, ev.Message.GroupID, c.uid, ev.Message.ID, c.hash[:]).Scan(&granted)
	if errors.Is(e, sql.ErrNoRows) {
		return true
	}
	if e != nil || !time.Now().Before(c.expires) || ctx.Err() != nil {
		return false
	}
	deadline, _ := ctx.Deadline()
	c.conn.SetWriteDeadline(minTime(deadline.Add(-250*time.Millisecond), c.expires))
	if c.conn.WriteJSON(ev) != nil {
		return false
	}
	return tx.Commit() == nil
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

type dmEvent struct {
	Type    string  `json:"type"`
	Message message `json:"message"`
}

func (s *server) writeDM(c *socket, ev dmEvent) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false
	}
	defer tx.Rollback()
	var granted int
	m := ev.Message
	e = tx.QueryRowContext(ctx, `SELECT 1 FROM contacts c JOIN messages m USING(a,b) WHERE c.accepted AND m.id=$1 AND $2 IN (m.sender,m.recipient)
 AND NOT m.deleted AND m.edited_at IS NULL AND EXISTS(SELECT 1 FROM sessions WHERE digest=$3 AND account=$2 AND expires>now())
 FOR SHARE OF c,m`, m.ID, c.uid, c.hash[:]).Scan(&granted)
	if errors.Is(e, sql.ErrNoRows) {
		return true
	}
	if e != nil || !time.Now().Before(c.expires) || ctx.Err() != nil {
		return false
	}
	deadline, _ := ctx.Deadline()
	c.conn.SetWriteDeadline(minTime(deadline.Add(-250*time.Millisecond), c.expires))
	if c.conn.WriteJSON(ev) != nil {
		return false
	}
	return tx.Commit() == nil
}
