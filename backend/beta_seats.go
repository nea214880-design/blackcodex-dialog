package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"
)

// No identity, tokens, signup metadata or count in the public status.
// The authoritative claim is a guarded UPDATE, not this advisory UI read.
const betaRoom = "SELECT NOT exhausted AND admitted < seat_limit FROM public_beta_seats WHERE singleton"
const betaClaim = `UPDATE public_beta_seats SET admitted=admitted+1,
 exhausted=(admitted+1>=seat_limit)
 WHERE singleton AND NOT exhausted AND admitted < seat_limit RETURNING admitted`

func betaFull(w http.ResponseWriter) {
	fail(w, http.StatusConflict, "Все места публичной беты заняты. Уже зарегистрированные пользователи могут войти.")
}

// Bound concurrent public status reads. No waiting queue and no tokens/IDs.
func (s *server) betaAvailability(ctx context.Context, needsMail bool) string {
	if !s.registration.open() {
		return "closed"
	}
	if s.db == nil || s.authFlow == nil || s.authFlow.sender == nil {
		return "unavailable"
	}
	select {
	case s.betaReadSlots <- struct{}{}:
		defer func() { <-s.betaReadSlots }()
	default:
		return "busy"
	}
	c, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	var room bool
	if err := s.db.QueryRowContext(c, betaRoom).Scan(&room); err != nil {
		return "unavailable"
	}
	if !room {
		return "full"
	}
	if needsMail {
		available, e := mailQuotaRoom(c, s.db, s.authFlow.mailQuota, "verify")
		if e != nil {
			return "unavailable"
		}
		if !available {
			return "paused"
		}
	}
	return "open"
}
func (s *server) betaReady(w http.ResponseWriter, r *http.Request, needsMail bool) bool {
	switch s.betaAvailability(r.Context(), needsMail) {
	case "open":
		return true
	case "closed":
		registrationClosed(w)
	case "full":
		betaFull(w)
	case "paused":
		fail(w, http.StatusLocked, "Набор временно приостановлен. Уже зарегистрированные пользователи могут войти.")
	case "busy":
		authTooMany(w)
	default:
		authUnavailable(w)
	}
	return false
}
func (s *server) betaStatus(w http.ResponseWriter, r *http.Request) {
	state := s.betaAvailability(r.Context(), true)
	if state == "busy" {
		authTooMany(w)
		return
	}
	if state == "unavailable" {
		authUnavailable(w)
		return
	}
	send(w, map[string]string{"state": state})
}
func claimBetaSeat(ctx context.Context, tx *sql.Tx) (bool, error) {
	var count int
	e := tx.QueryRowContext(ctx, betaClaim).Scan(&count)
	if e == sql.ErrNoRows {
		return false, nil
	}
	return e == nil, e
}
