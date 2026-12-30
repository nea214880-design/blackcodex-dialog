package main

// Private operator command, never routed over HTTP; requires database access.
// Read a bounded JSON document on stdin; credentials never become command arguments.
import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"io"
	"net/mail"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

type accountInput struct{ Name, Username, Password, Email string }

func readAccount(in io.Reader) (accountInput, error) {
	invalid := errors.New("invalid account input; require one bounded JSON object with email, name, username and password")
	data, err := io.ReadAll(io.LimitReader(in, 8193))
	if err != nil || len(data) > 8192 {
		return accountInput{}, invalid
	}
	var a accountInput
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&a) != nil || d.Decode(new(any)) != io.EOF {
		return accountInput{}, invalid
	}
	a.Email = strings.ToLower(strings.TrimSpace(a.Email))
	m, err := mail.ParseAddress(a.Email)
	if err != nil || m.Address != a.Email || len(a.Email) > 254 || utf8.RuneCountInString(a.Password) < 8 || len(a.Password) > 72 || strings.TrimSpace(a.Password) == "" {
		return accountInput{}, invalid
	}
	u := user{Name: a.Name, Username: a.Username}
	if normalizeProfile(&u) != "" {
		return accountInput{}, invalid
	}
	a.Name = u.Name
	a.Username = u.Username
	return a, nil
}
func provisionAccount(in io.Reader) error {
	a, e := readAccount(in)
	if e != nil {
		return e
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		return errors.New("database unavailable")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var schema int
	if db.QueryRowContext(ctx, "SELECT COALESCE(max(version),0) FROM dialog_migrations").Scan(&schema) != nil || schema != 9 {
		return errors.New("initialize app first; expected schema 9")
	}
	digest, e := bcrypt.GenerateFromPassword([]byte(a.Password), cost)
	if e != nil {
		return errors.New("password processing failed")
	}
	cap, e := authAccountCapFromEnv()
	if e != nil {
		return e
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return errors.New("database unavailable")
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", authAdmissionLock); e != nil {
		return errors.New("database unavailable")
	}
	var n int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&n); e != nil {
		return errors.New("database unavailable")
	}
	if n >= cap {
		return errors.New("account cap reached")
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO users(name,username,email,password_hash,email_verification_state) VALUES($1,$2,$3,$4,'operator')", a.Name, a.Username, a.Email, digest)
	if e != nil {
		return errors.New("account was not created (duplicate or database error)")
	}
	if e = tx.Commit(); e != nil {
		return errors.New("account creation not confirmed")
	}
	return nil
}
