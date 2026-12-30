package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
)

// Count ALL reservations (including failed/ambiguous delivery), not only the
// ones SMTP acknowledged. One ledger, one database clock, one advisory lock.
// 744 hours is 31 elapsed days; no guess about the provider's reset date.
const authMailWindowHours = 744

type authMailQuota struct {
	daily, window, resetReserve int
}

func (q authMailQuota) valid() bool {
	return q.daily >= 1 && q.daily <= 1000 && q.window >= 0 && q.window <= 100000 &&
		q.resetReserve >= 0 && q.resetReserve <= q.window && (q.window == 0 || q.resetReserve >= 1)
}

func nonnegativeMailEnv(name string, fallback int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	n, e := strconv.Atoi(raw)
	if e != nil || n < 0 || n > 100000 || strconv.Itoa(n) != raw {
		return 0, errors.New("invalid auth limit configuration: " + name)
	}
	return n, nil
}

func authQuotaFromEnv() (authMailQuota, error) {
	daily, e := authMailCapFromEnv()
	if e != nil {
		return authMailQuota{}, e
	}
	window, e := nonnegativeMailEnv("DIALOG_AUTH_MAIL_31DAY_CAP", authDefaultMailWindowCap)
	if e != nil {
		return authMailQuota{}, e
	}
	reserve, e := nonnegativeMailEnv("DIALOG_AUTH_MAIL_RESET_RESERVE", min(authDefaultMailResetReserve, window))
	if e != nil {
		return authMailQuota{}, e
	}
	q := authMailQuota{daily, window, reserve}
	if !q.valid() {
		return authMailQuota{}, errors.New("invalid auth mail quota")
	}
	return q, nil
}

type mailQuotaReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Read-only availability is advisory. For admission the caller holds the
// transaction's authMailLock, so multiple processes cannot overspend.
func mailQuotaRoom(ctx context.Context, db mailQuotaReader, q authMailQuota, purpose string) (bool, error) {
	if !q.valid() || (purpose != "verify" && purpose != "reset") {
		return false, errors.New("invalid mail quota")
	}
	var day, total, verify int
	e := db.QueryRowContext(ctx, `
 WITH now AS (SELECT clock_timestamp() t)
 SELECT count(*) FILTER(WHERE attempted_at>now.t-interval '24 hours'),
 count(*),count(*) FILTER(WHERE purpose='verify')
 FROM auth_mail_attempts,now
 WHERE attempted_at>now.t-make_interval(hours=>$1)`, authMailWindowHours).Scan(&day, &total, &verify)
	if e != nil {
		return false, e
	}
	return day < q.daily && total < q.window && (purpose == "reset" || verify < q.window-q.resetReserve), nil
}

// Same transaction as token issuance: deny/failure rolls back rotation as well.
// Reset and verification share the lock and the total cap. Reserved capacity for
// reset is consumed ONLY by resets; no queue, resend or failed delivery bypass.
func reserveAuthMailTx(ctx context.Context, tx *sql.Tx, q authMailQuota, purpose string) (int64, error) {
	if _, e := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", authMailLock); e != nil {
		return 0, e
	}
	if _, e := tx.ExecContext(ctx, "DELETE FROM auth_mail_attempts WHERE attempted_at<=clock_timestamp()-make_interval(hours=>$1)", authMailWindowHours); e != nil {
		return 0, e
	}
	room, e := mailQuotaRoom(ctx, tx, q, purpose)
	if e != nil || !room {
		return 0, e
	}
	var id int64
	e = tx.QueryRowContext(ctx, "INSERT INTO auth_mail_attempts(purpose) VALUES($1) RETURNING id", purpose).Scan(&id)
	return id, e
}
