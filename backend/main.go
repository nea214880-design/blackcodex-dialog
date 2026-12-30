package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

//go:embed migrations/001.sql
var initial string

//go:embed migrations/002.sql
var groupsSchema string

//go:embed migrations/003.sql
var socialSchema string

//go:embed migrations/storage.sql
var storageSchema string

//go:embed migrations/004.sql
var expressionSchema string

//go:embed migrations/005.sql
var voiceSchema string

//go:embed migrations/006.sql
var eyeSchema string

//go:embed migrations/007.sql
var sessionSchema string

//go:embed migrations/008.sql
var authSchema string

//go:embed migrations/009.sql
var betaSeatsSchema string

type server struct {
	betaReadSlots chan struct{}
	metrics       *appMetrics
	registration  *signupControl
	deployment    deploymentProfile
	loginIPs      loginIPLimiter
	voice         voiceRuntime
	db            *sql.DB
	hub           hub
	cookie        string
	authSlots     chan struct{}
	authLimit     authLimiter
	actions       actionLimiter
	dummy         []byte
	authFlow      *authState
	authQuota     *authMailQuota
	authRateSlots chan struct{}
}

func migrate(db *sql.DB) error {
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("SELECT pg_advisory_xact_lock(34172930); CREATE TABLE IF NOT EXISTS dialog_migrations(version integer PRIMARY KEY)"); e != nil {
		return e
	}
	var v int
	if e = tx.QueryRow("SELECT coalesce(max(version),0) FROM dialog_migrations").Scan(&v); e != nil {
		return e
	}
	switch v {
	case 0:
		if _, e = tx.Exec(initial); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO dialog_migrations VALUES(1)"); e != nil {
			return e
		}
		fallthrough
	case 1:
		if _, e = tx.Exec(groupsSchema); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO dialog_migrations VALUES(2)"); e != nil {
			return e
		}
		fallthrough
	case 2:
		if _, e = tx.Exec(socialSchema); e != nil {
			return e
		}
		if _, e = tx.Exec(storageSchema); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO dialog_migrations VALUES(3)"); e != nil {
			return e
		}
		fallthrough
	case 3:
		if _, e = tx.Exec(expressionSchema); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO dialog_migrations VALUES(4)"); e != nil {
			return e
		}
		fallthrough
	case 4:
		if _, e = tx.Exec(voiceSchema); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO dialog_migrations VALUES(5)"); e != nil {
			return e
		}
		fallthrough
	case 5:
		if _, e = tx.Exec(eyeSchema); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO dialog_migrations VALUES(6)"); e != nil {
			return e
		}
		fallthrough
	case 6:
		if _, e = tx.Exec(sessionSchema); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO dialog_migrations VALUES(7)"); e != nil {
			return e
		}
		fallthrough
	case 7:
		if _, e = tx.Exec(authSchema); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO dialog_migrations VALUES(8)"); e != nil {
			return e
		}
		fallthrough
	case 8:
		if _, e = tx.Exec(betaSeatsSchema); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO dialog_migrations VALUES(9)"); e != nil {
			return e
		}
	case 9:
	default:
		return fmt.Errorf("unsupported schema %d", v)
	}
	return tx.Commit()
}
func main() {
	profile, pe := deploymentFromEnv()
	if pe != nil {
		log.Fatal(pe)
	}
	accountCap, ae := authAccountCapFromEnv()
	if ae != nil {
		log.Fatal(ae)
	}
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "provision-account" || !profile.public() {
			log.Fatal("unsupported command/profile")
		}
		if err := provisionAccount(os.Stdin); err != nil {
			log.Fatal(err)
		}
		return
	}
	sender, me := newAuthMailerFromEnv(profile)
	if me != nil {
		log.Fatal("invalid authentication mail configuration")
	}
	mailQuota, ce := authQuotaFromEnv()
	if ce != nil {
		log.Fatal(ce)
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18780"
	}
	host, port, e := net.SplitHostPort(addr)
	if e != nil || host != "127.0.0.1" && host != "localhost" && host != "::1" {
		log.Fatal("LISTEN_ADDR must be loopback")
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		log.Fatal("PostgreSQL connection failed")
	}
	defer db.Close()
	db.SetMaxOpenConns(12)
	if e = initStorage(); e != nil {
		log.Fatal("media: ", e)
	}
	if e = migrate(db); e != nil {
		log.Fatal("migration: ", e)
	}
	s := &server{db: db, registration: newSignupControl(os.Getenv("DIALOG_REGISTRATION_POLICY_FILE")), cookie: profile.cookieName(port), deployment: profile, authSlots: make(chan struct{}, 4), dummy: dummyPassword()}
	s.authQuota = &mailQuota
	if e = s.voiceBoot(); e != nil {
		log.Fatal("voice startup: ", e)
	}
	handler, e := s.installMetrics(profile.guard(port, s.routes()))
	if e != nil {
		log.Fatal(e)
	}
	s.startAuthFlows(context.Background(), sender, accountCap)
	srv := http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	log.Print("DIALOG http://", addr)
	go s.scheduler()
	log.Fatal(srv.ListenAndServe())
}

var uploadPath = regexp.MustCompile("^/api/(me/avatar|messages/[0-9]+|groups/[0-9]+/messages)$")

func guard(port string, next http.Handler) http.Handler {
	return (deploymentProfile{}).guard(port, next)
}
func (profile deploymentProfile) guard(port string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if !profile.allowedRequest(port, r) {
			fail(w, 403, "Недопустимый адрес")
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), profileContextKey{}, profile))
		if profile.public() {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self' "+websocketOrigin(r)+"; base-uri 'none'; frame-ancestors 'none'; object-src 'none'")
		write := r.Method != "GET" && r.Method != "HEAD"
		if (write || r.URL.Path == "/api/ws" || r.Header.Get("Origin") != "") && !sameOrigin(r) {
			fail(w, 403, "Недопустимый источник")
			return
		}
		// Only the fixed, same-origin LiveKit WebSocket may stream past the
		// normal HTTP budget. Its own authentication and upstream handshake
		// are bounded; hijacked connections retain client cancellation.
		if rtcUpgradeRequest(r) && sameOrigin(r) {
			next.ServeHTTP(w, r)
			return
		}
		budget := 20 * time.Second
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/files/") {
			budget = 2 * time.Minute
		}
		if write {
			typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if typ == "multipart/form-data" && r.Method == "POST" && uploadPath.MatchString(r.URL.Path) {
				budget = 2 * time.Minute
			} else if typ != "application/json" {
				fail(w, 415, "Требуется JSON")
				return
			}
		}
		if budget > 20*time.Second {
			ctrl := http.NewResponseController(w)
			ctrl.SetReadDeadline(time.Now().Add(budget))
			ctrl.SetWriteDeadline(time.Now().Add(budget))
		}
		ctx, cancel := context.WithTimeout(r.Context(), budget)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func sameOrigin(r *http.Request) bool {
	p, _ := r.Context().Value(profileContextKey{}).(deploymentProfile)
	origin := "http://" + r.Host
	if p.public() {
		origin = p.origin
	}
	return len(r.Header.Values("Origin")) == 1 && r.Header.Get("Origin") == origin
}

var ok = map[string]bool{"ok": true}

func send(w http.ResponseWriter, val any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(val)
}
func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	send(w, map[string]string{"error": msg})
}
func check(w http.ResponseWriter, e error) bool {
	if e == nil {
		return true
	}
	var pg *pq.Error
	switch {
	case errors.Is(e, sql.ErrNoRows):
		fail(w, 404, "Запись не найдена")
	case errors.As(e, &pg) && pg.Code == "23505":
		switch pg.Constraint {
		case "users_username_key":
			fail(w, 409, "Имя пользователя уже занято")
		case "users_email_key":
			fail(w, 409, "Эта почта уже зарегистрирована")
		default:
			fail(w, 409, "Запись уже существует")
		}
	case errors.As(e, &pg) && pg.Code == "23503":
		fail(w, 404, "Пользователь не найден")
	default:
		log.Printf("operation failed: %T", e)
		fail(w, 500, "Не удалось выполнить операцию")
	}
	return false
}
func parse(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "Некорректные данные")
		return false
	}
	return true
}
func peer(w http.ResponseWriter, r *http.Request, me int64) (int64, bool) {
	n, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil || n <= 0 || n == me {
		fail(w, 400, "Неверный собеседник")
		return 0, false
	}
	return n, true
}

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	for _, name := range []string{"/rtc", "/rtc/v1", "/rtc/validate", "/rtc/v1/validate"} {
		mux.HandleFunc("GET "+rtcPrefix+name, s.rtcEndpoint)
	}
	mux.HandleFunc("GET /api/calls", s.require(s.callList))
	mux.HandleFunc("GET /api/calls/history", s.require(s.callHistory))
	mux.HandleFunc("POST /api/calls", s.require(s.callAction))
	mux.HandleFunc("POST /api/calls/{id}/{action}", s.require(s.callAction))
	mux.HandleFunc("GET /api/users/{id}", s.require(s.profile))
	mux.HandleFunc("POST /api/me/avatar", s.require(s.avatar))
	mux.HandleFunc("DELETE /api/me/avatar", s.require(s.avatar))
	mux.HandleFunc("GET /api/files/{key}", s.require(s.file))
	for _, base := range []string{"/api/messages/{id}", "/api/groups/{id}/messages"} {
		// A two-param route avoids an ambiguous /scheduled/reactions intersection.
		mux.HandleFunc("DELETE "+base+"/{first}/{second}", s.require(func(w http.ResponseWriter, r *http.Request, a session) {
			first, second := r.PathValue("first"), r.PathValue("second")
			switch {
			case first == "scheduled":
				r.SetPathValue("mid", second)
				s.conversation(base == "/api/groups/{id}/messages", "cancel")(w, r, a)
			case second == "reactions":
				r.SetPathValue("mid", first)
				s.conversation(base == "/api/groups/{id}/messages", "removeReaction")(w, r, a)
			default:
				http.NotFound(w, r)
			}
		}))
		for _, route := range []struct{ method, path, action string }{
			{"GET", "/{mid}/reactions", "listReactions"}, {"POST", "/{mid}/reactions", "toggleReaction"},
			{"GET", "", "history"}, {"POST", "", "send"}, {"PATCH", "/{mid}", "edit"}, {"DELETE", "/{mid}", "delete"}, {"POST", "/{mid}/vote", "vote"}, {"POST", "/{mid}/close", "close"},
			{"GET", "/scheduled", "scheduled"}, {"PATCH", "/scheduled/{mid}", "reschedule"},
		} {
			mux.HandleFunc(route.method+" "+base+route.path, s.require(s.conversation(base == "/api/groups/{id}/messages", route.action)))
		}
	}
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if check(w, s.db.PingContext(r.Context())) {
			send(w, ok)
		}
	})
	mux.HandleFunc("GET /api/registration-status", s.betaStatus)
	mux.HandleFunc("POST /api/register", s.auth)
	mux.HandleFunc("POST /api/login", s.auth)
	mux.HandleFunc("POST /api/auth/verify", s.verifyEmail)
	mux.HandleFunc("POST /api/auth/resend", s.authAddressRequest("resend"))
	mux.HandleFunc("POST /api/auth/forgot", s.authAddressRequest("forgot"))
	mux.HandleFunc("POST /api/auth/reset", s.resetPassword)
	mux.HandleFunc("POST /api/logout", s.require(s.logout))
	mux.HandleFunc("GET /api/sessions", s.require(s.sessionsList))
	mux.HandleFunc("DELETE /api/sessions/{id}", s.require(s.sessionsRevoke))
	mux.HandleFunc("POST /api/me/password", s.require(s.changePassword))
	mux.HandleFunc("GET /api/me", s.require(s.me))
	mux.HandleFunc("PATCH /api/me", s.require(s.me))
	mux.HandleFunc("GET /api/users", s.require(s.search))
	mux.HandleFunc("GET /api/contacts", s.require(s.contacts))
	mux.HandleFunc("POST /api/friends/{id}/{action}", s.require(s.friend))
	mux.HandleFunc("GET /api/chats", s.require(s.chats))
	mux.HandleFunc("POST /api/messages/{id}/read", s.require(s.dmRead))
	mux.HandleFunc("GET /api/groups", s.require(s.groups))
	mux.HandleFunc("POST /api/groups", s.require(s.createGroup))
	mux.HandleFunc("GET /api/groups/{id}", s.require(s.groups))
	mux.HandleFunc("PATCH /api/groups/{id}", s.require(s.changeGroup))
	mux.HandleFunc("POST /api/groups/{id}/{action}", s.require(s.changeGroup))
	mux.HandleFunc("GET /api/ws", s.require(s.ws))
	mux.HandleFunc("/api/", http.NotFound)
	if dir := os.Getenv("STATIC_DIR"); dir != "" {
		mux.Handle("/", http.FileServer(http.Dir(dir)))
	}

	return mux
}
