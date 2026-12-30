package main

// Account mail transport. The configuration is opt-in and independent of request
// headers. SMTP is never a plaintext transport. Do not log protocol responses:
// a relay may reflect recipients, credentials, or the message body in an error.
import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type mailSender interface {
	Send(ctx context.Context, kind, email, token string) error
}

var (
	errAuthMailConfig = errors.New("invalid account mail configuration")
	errAuthMailSend   = errors.New("account mail delivery failed")
)

const authMailTimeout = 8 * time.Second

type authSMTP struct {
	origin, mode, host, port, from, username, password string
	// Only tests inject these. Production always validates system trust and SNI.
	roots *x509.CertPool
	dial  func(context.Context, string, string) (net.Conn, error)
}

// Do not render the configuration via common fmt/log diagnostic formats.
func (*authSMTP) String() string   { return "account mail transport" }
func (*authSMTP) GoString() string { return "account mail transport" }

func authMailDNS(s string) bool {
	if len(s) > 253 || strings.ToLower(s) != s || net.ParseIP(s) != nil {
		return false
	}
	labels := strings.Split(s, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if len(l) == 0 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

// Defense in depth: deploymentFromEnv already establishes this profile at
// startup. No request-derived, alternate-origin, or fragment-carrying value.
func authMailOrigin(p deploymentProfile) bool {
	u, err := url.Parse(p.origin)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host != p.host ||
		p.origin != "https://"+u.Host || !authMailDNS(u.Hostname()) {
		return false
	}
	if u.Host == u.Hostname() {
		return true
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port > 0 && port != 443 &&
		u.Host == net.JoinHostPort(u.Hostname(), strconv.FormatUint(port, 10))
}

func authMailAddress(s string) bool {
	if len(s) == 0 || len(s) > 254 {
		return false
	}
	for _, b := range []byte(s) {
		// Header and envelope share one validated ASCII bare mailbox. No display
		// names, comments, whitespace, controls, or SMTPUTF8 assumptions.
		if b < 33 || b > 126 {
			return false
		}
	}
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Name == "" && addr.Address == s && strings.Contains(s, "@")
}

func authMailCredential(s string, max int) bool {
	if s == "" || len(s) > max || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func authMailPassword(path string) (string, bool) {
	// Docker bind mount/secret should be a dedicated regular read-only file.
	// Linux: allow owner rw and optional group read for the service user only.
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", false
	}
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0137 != 0 || st.Size() > 4096 {
		return "", false
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(st, actual) || actual.Mode().Perm()&0137 != 0 || actual.Size() > 4096 {
		return "", false
	}
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(b) > 4096 {
		return "", false
	}
	// Strip exactly one terminal CRLF or LF, not arbitrary whitespace.
	s := string(b)
	if strings.HasSuffix(s, "\n") {
		s = strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
	}
	return s, authMailCredential(s, 4096)
}

func newAuthMailerFromEnv(profile deploymentProfile) (mailSender, error) {
	mode := os.Getenv("DIALOG_AUTH_SMTP_MODE")
	host := os.Getenv("DIALOG_AUTH_SMTP_HOST")
	port := os.Getenv("DIALOG_AUTH_SMTP_PORT")
	from := os.Getenv("DIALOG_AUTH_SMTP_FROM")
	user := os.Getenv("DIALOG_AUTH_SMTP_USERNAME")
	passfile := os.Getenv("DIALOG_AUTH_SMTP_PASSWORD_FILE")
	if os.Getenv("DIALOG_AUTH_SMTP_PASSWORD") != "" {
		// Credentials are accepted only from the protected file interface.
		return nil, errAuthMailConfig
	}
	if mode == "" {
		if host != "" || port != "" || from != "" || user != "" || passfile != "" {
			return nil, errAuthMailConfig
		}
		return nil, nil
	}
	var expected string
	switch mode {
	case "implicit-tls":
		expected = "465"
	case "starttls":
		expected = "587"
	default:
		return nil, errAuthMailConfig
	}
	if port == "" {
		port = expected
	}
	if port != expected || !authMailOrigin(profile) || !authMailDNS(host) || !authMailAddress(from) ||
		(user == "") != (passfile == "") {
		return nil, errAuthMailConfig
	}
	m := &authSMTP{origin: profile.origin, mode: mode, host: host, port: port, from: from, username: user}
	if user != "" {
		if !authMailCredential(user, 512) {
			return nil, errAuthMailConfig
		}
		var ok bool
		m.password, ok = authMailPassword(passfile)
		if !ok {
			return nil, errAuthMailConfig
		}
	}
	return m, nil
}

func authMailToken(t string) bool {
	// Token contract: 32 bytes from crypto/rand represented as lower-case hex.
	if len(t) != 64 {
		return false
	}
	for _, c := range t {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (m *authSMTP) message(kind, email, token string) (string, bool) {
	if !authMailAddress(email) || !authMailToken(token) {
		return "", false
	}
	var subject, intro string
	switch kind {
	case "verify":
		subject = "Подтвердите адрес почты BLACK CODEX DIALOG"
		intro = "Чтобы подтвердить адрес электронной почты, откройте ссылку ниже."
	case "reset":
		subject = "Сброс пароля BLACK CODEX DIALOG"
		intro = "Чтобы задать новый пароль, откройте ссылку ниже."
	default:
		return "", false
	}
	fragment := url.Values{"dialog-auth": {kind}, "token": {token}}.Encode()
	body := intro + "\r\n\r\n" + m.origin + "/#" + fragment +
		"\r\n\r\nЕсли вы не отправляли этот запрос, проигнорируйте письмо.\r\n" +
		"Не передавайте ссылку другим людям.\r\n"
	b64 := base64.StdEncoding.EncodeToString([]byte(body))
	var b strings.Builder
	b.WriteString("From: " + m.from + "\r\nTo: " + email + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("UTF-8", subject) + "\r\n")
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	for len(b64) > 76 {
		b.WriteString(b64[:76] + "\r\n")
		b64 = b64[76:]
	}
	b.WriteString(b64 + "\r\n")
	return b.String(), true
}

// Send uses a single connection and one message submission. A failure is
// intentionally generic and never retried by this adapter. Deadlines cover both
// the TLS handshake and the complete SMTP transaction, not just connect.
func (m *authSMTP) Send(ctx context.Context, kind, email, token string) error {
	msg, ok := m.message(kind, email, token)
	if !ok || ctx == nil || ctx.Err() != nil {
		return errAuthMailSend
	}
	ctx, cancel := context.WithTimeout(ctx, authMailTimeout)
	defer cancel()
	dial := m.dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	conn, err := dial(ctx, "tcp", net.JoinHostPort(m.host, m.port))
	if err != nil {
		return errAuthMailSend
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return errAuthMailSend
	}
	tlsConfig := &tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12, RootCAs: m.roots}
	var secureConn net.Conn = conn
	switch m.mode {
	case "implicit-tls":
		t := tls.Client(conn, tlsConfig)
		if t.HandshakeContext(ctx) != nil {
			return errAuthMailSend
		}
		secureConn = t
	case "starttls":
		// SMTP greeting/EHLO/STARTTLS are the only plaintext traffic.
	default:
		return errAuthMailSend
	}
	client, err := smtp.NewClient(secureConn, m.host)
	if err != nil {
		return errAuthMailSend
	}
	defer client.Close()
	origin, err := url.Parse(m.origin)
	if err != nil || !authMailDNS(origin.Hostname()) || client.Hello(origin.Hostname()) != nil {
		return errAuthMailSend
	}
	if m.mode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok || client.StartTLS(tlsConfig) != nil {
			return errAuthMailSend
		}
	}
	state, secure := client.TLSConnectionState()
	if !secure || state.Version < tls.VersionTLS12 || len(state.VerifiedChains) == 0 {
		return errAuthMailSend
	}
	if m.username != "" {
		// AUTH PLAIN is permitted only inside the verified TLS session.
		if ok, modes := client.Extension("AUTH"); !ok || !authMailPlain(modes) ||
			client.Auth(smtp.PlainAuth("", m.username, m.password, m.host)) != nil {
			return errAuthMailSend
		}
	}
	if client.Mail(m.from) != nil || client.Rcpt(email) != nil {
		return errAuthMailSend
	}
	data, err := client.Data()
	if err != nil {
		return errAuthMailSend
	}
	if _, err := io.WriteString(data, msg); err != nil {
		// Do not send the DATA terminator after a partial write.
		return errAuthMailSend
	}
	if data.Close() != nil {
		return errAuthMailSend
	}
	// DATA received final acknowledgement: a subsequent QUIT failure does not
	// undo acceptance and must not provoke a second submission. Give the
	// graceful close a small bound within the original transaction deadline.
	if quitBy := time.Now().Add(300 * time.Millisecond); quitBy.Before(deadline) {
		_ = conn.SetDeadline(quitBy)
	}
	_ = client.Quit()
	return nil
}

func authMailPlain(modes string) bool {
	for _, mode := range strings.Fields(modes) {
		if strings.EqualFold(mode, "PLAIN") {
			return true
		}
	}
	return false
}
