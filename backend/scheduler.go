package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"
)

type scheduled struct {
	ID   int64     `json:"id"`
	Text string    `json:"text"`
	At   time.Time `json:"scheduledAt"`
}

func (s *server) schedule(w http.ResponseWriter, r *http.Request, tx *sql.Tx, t thread, action string, id int64, in draft) {
	ctx := r.Context()
	var response any = ok
	var item scheduled
	switch action {
	case "scheduled":
		rows, e := tx.QueryContext(ctx, "SELECT id,body,due FROM schedules WHERE sender=$1 AND is_group=$2 AND target=$3 ORDER BY due,id", t.uid, t.group, t.target)
		if !check(w, e) {
			return
		}
		defer rows.Close()
		list := []scheduled{}
		for rows.Next() {
			if !check(w, rows.Scan(&item.ID, &item.Text, &item.At)) {
				return
			}
			list = append(list, item)
		}
		if !check(w, rows.Err()) {
			return
		}
		response = list
	case "cancel":
		e := tx.QueryRowContext(ctx, "DELETE FROM schedules WHERE sender=$1 AND is_group=$2 AND target=$3 AND id=$4 RETURNING id", t.uid, t.group, t.target, id).Scan(&item.ID)
		if !check(w, e) {
			return
		}
	default:
		if in.Poll != nil || in.ReplyTo != 0 || in.ScheduledAt == nil || !in.ScheduledAt.After(time.Now()) {
			fail(w, 400, "Укажите текст и время в будущем")
			return
		}
		q := "INSERT INTO schedules(sender,is_group,target,body,due) VALUES($1,$2,$3,$4,$5)"
		args := []any{t.uid, t.group, t.target, in.Text, *in.ScheduledAt}
		if action == "reschedule" {
			q = "UPDATE schedules SET body=$4,due=$5 WHERE sender=$1 AND is_group=$2 AND target=$3 AND id=$6"
			args = append(args, id)
		}
		e := tx.QueryRowContext(ctx, q+" RETURNING id,body,due", args...).Scan(&item.ID, &item.Text, &item.At)
		if !check(w, e) {
			return
		}
		response = item
	}
	if !check(w, tx.Commit()) {
		return
	}
	if action != "scheduled" {
		s.hub.notify(refresh, t.uid)
	}
	send(w, response)
}
func (s *server) scheduler() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for range tick.C {
		for n := 0; n < 50; n++ {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			e := s.deliver(ctx)
			cancel()
			if e != nil {
				if !errors.Is(e, sql.ErrNoRows) {
					log.Printf("scheduled delivery deferred: %T", e)
				}
				break
			}
		}
	}
}

// All paths acquire conversation first, then the schedule. Claim, insert and
// consume atomically, so a crash cannot duplicate a delivered row.
func (s *server) deliver(ctx context.Context) error {
	var t thread
	var id int64
	e := s.db.QueryRowContext(ctx, "SELECT id,sender,is_group,target FROM schedules WHERE due<=now() ORDER BY due,id LIMIT 1").Scan(&id, &t.uid, &t.group, &t.target)
	if e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	e = t.lock(ctx, tx)
	if errors.Is(e, sql.ErrNoRows) {
		_, e = tx.ExecContext(ctx, "DELETE FROM schedules WHERE id=$1", id)
		if e != nil {
			return e
		}
		return tx.Commit()
	}
	if e != nil {
		return e
	}
	var text string
	e = tx.QueryRowContext(ctx, "DELETE FROM schedules WHERE id=$1 AND due<=clock_timestamp() RETURNING body", id).Scan(&text)
	if e != nil {
		return e
	}
	mid, e := t.insert(ctx, tx, draft{Text: text}, nil)
	if e != nil {
		return e
	}
	data, e := t.items(ctx, tx, mid)
	if e != nil {
		return e
	}
	if len(data) != 1 {
		return errors.New("scheduled insert not visible")
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	s.announce(t, data[0])
	s.hub.notify(refresh, t.uid)
	return nil
}
