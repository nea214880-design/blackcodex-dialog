package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"mime"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	mailTestHost  = "smtp.example.invalid"
	mailTestFrom  = "noreply@example.invalid"
	mailTestTo    = "synthetic@example.invalid"
	mailTestToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	mailTestUser  = "test-user"
	mailTestPass  = "fixture-only-password"
)

func mailTestEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"MODE", "HOST", "PORT", "FROM", "USERNAME", "PASSWORD_FILE", "PASSWORD"} {
		t.Setenv("DIALOG_AUTH_SMTP_"+name, "")
	}
}

func mailTestProfile() deploymentProfile {
	return deploymentProfile{origin: "https://dialog.example.invalid:8443", host: "dialog.example.invalid:8443"}
}

func mailTestEnabled(t *testing.T, mode, host string) {
	t.Helper()
	mailTestEnv(t)
	t.Setenv("DIALOG_AUTH_SMTP_MODE", mode)
	t.Setenv("DIALOG_AUTH_SMTP_HOST", host)
	t.Setenv("DIALOG_AUTH_SMTP_FROM", mailTestFrom)
}

func TestAuthMailEnvironment(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		mailTestEnv(t)
		s, err := newAuthMailerFromEnv(deploymentProfile{})
		if err != nil || s != nil {
			t.Fatal("disabled configuration must not create transport")
		}
		t.Setenv("DIALOG_AUTH_SMTP_HOST", mailTestHost)
		if s, e := newAuthMailerFromEnv(mailTestProfile()); s != nil || e != errAuthMailConfig {
			t.Fatal("partial disabled config accepted")
		}
	})
	for mode, port := range map[string]string{"implicit-tls": "465", "starttls": "587"} {
		t.Run(mode, func(t *testing.T) {
			mailTestEnabled(t, mode, mailTestHost)
			s, err := newAuthMailerFromEnv(mailTestProfile())
			if err != nil || s == nil {
				t.Fatal("valid config rejected")
			}
			m := s.(*authSMTP)
			if m.host != mailTestHost || m.port != port || m.origin != mailTestProfile().origin {
				t.Fatal("configuration mismatch")
			}
			t.Setenv("DIALOG_AUTH_SMTP_PORT", port)
			if _, e := newAuthMailerFromEnv(mailTestProfile()); e != nil {
				t.Fatal("explicit valid port rejected")
			}
			t.Setenv("DIALOG_AUTH_SMTP_PORT", "25")
			if _, e := newAuthMailerFromEnv(mailTestProfile()); e != errAuthMailConfig {
				t.Fatal("plaintext port accepted")
			}
		})
	}
	for i, change := range []struct{ key, value string }{
		{"MODE", "plain"}, {"MODE", "STARTTLS"}, {"HOST", "127.0.0.1"},
		{"HOST", "smtp..example.invalid"}, {"HOST", "smtp.example.invalid:587"},
		{"HOST", "SMTP.example.invalid"}, {"FROM", "Attacker <noreply@example.invalid>"},
		{"FROM", "sender@example.invalid\r\nBcc: other@example.invalid"},
		{"FROM", "bad sender@example.invalid"}, {"USERNAME", "not paired"},
		{"PASSWORD_FILE", "/not/paired"}, {"PASSWORD", "never-allowed-inline"},
		{"PORT", "0465"}, {"PORT", "587"},
	} {
		t.Run(fmt.Sprintf("bad-%d", i), func(t *testing.T) {
			mailTestEnabled(t, "implicit-tls", mailTestHost)
			t.Setenv("DIALOG_AUTH_SMTP_"+change.key, change.value)
			if m, err := newAuthMailerFromEnv(mailTestProfile()); m != nil || err != errAuthMailConfig {
				t.Fatal("invalid configuration accepted or leaked error")
			}
		})
	}
	for i, p := range []deploymentProfile{
		{}, {origin: "http://dialog.example.invalid", host: "dialog.example.invalid"},
		{origin: "https://dialog.example.invalid", host: "other.example.invalid"},
		{origin: "https://dialog.example.invalid/path", host: "dialog.example.invalid"},
		{origin: "https://dialog.example.invalid/#secret", host: "dialog.example.invalid"},
		{origin: "https://127.0.0.1", host: "127.0.0.1"},
		{origin: "https://dialog.example.invalid:443", host: "dialog.example.invalid:443"},
	} {
		t.Run(fmt.Sprintf("bad-profile-%d", i), func(t *testing.T) {
			mailTestEnabled(t, "starttls", mailTestHost)
			if m, err := newAuthMailerFromEnv(p); m != nil || err != errAuthMailConfig {
				t.Fatal("unvalidated origin accepted")
			}
		})
	}
}

func TestAuthMailPasswordFile(t *testing.T) {
	mailTestEnabled(t, "starttls", mailTestHost)
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte(mailTestPass+"\r\n"), 0600); err != nil {
		t.Fatal("test setup")
	}
	t.Setenv("DIALOG_AUTH_SMTP_USERNAME", mailTestUser)
	t.Setenv("DIALOG_AUTH_SMTP_PASSWORD_FILE", file)
	m, err := newAuthMailerFromEnv(mailTestProfile())
	if err != nil || m.(*authSMTP).password != mailTestPass {
		t.Fatal("protected file rejected")
	}
	if strings.Contains(fmt.Sprintf("%+v %#v", m, m), mailTestPass) {
		t.Fatal("configuration string leaks credentials")
	}
	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal("test setup")
	}
	if _, e := newAuthMailerFromEnv(mailTestProfile()); e != errAuthMailConfig {
		t.Fatal("world-readable secret accepted")
	}
	if err := os.Chmod(file, 0600); err != nil {
		t.Fatal("test setup")
	}
	for _, bad := range []string{"", "password\nmore", "password\x00", strings.Repeat("x", 4097)} {
		if err := os.WriteFile(file, []byte(bad), 0600); err != nil {
			t.Fatal("test setup")
		}
		if _, e := newAuthMailerFromEnv(mailTestProfile()); e != errAuthMailConfig {
			t.Fatal("invalid file contents accepted")
		}
	}
	if err := os.WriteFile(file, []byte(mailTestPass), 0600); err != nil {
		t.Fatal("test setup")
	}
	link := filepath.Join(filepath.Dir(file), "link")
	if err := os.Symlink(file, link); err == nil {
		t.Setenv("DIALOG_AUTH_SMTP_PASSWORD_FILE", link)
		if _, e := newAuthMailerFromEnv(mailTestProfile()); e != errAuthMailConfig {
			t.Fatal("symlink accepted")
		}
	}
	t.Setenv("DIALOG_AUTH_SMTP_PASSWORD_FILE", filepath.Dir(file))
	if _, e := newAuthMailerFromEnv(mailTestProfile()); e != errAuthMailConfig {
		t.Fatal("directory accepted")
	}
}

func TestAuthMailTemplate(t *testing.T) {
	m := &authSMTP{from: mailTestFrom, origin: mailTestProfile().origin}
	for _, kind := range []string{"verify", "reset"} {
		raw, ok := m.message(kind, mailTestTo, mailTestToken)
		if !ok {
			t.Fatal("valid template rejected")
		}
		checkAuthMail(t, raw, kind)
	}
	for _, x := range []struct{ kind, to, token string }{
		{"invite", mailTestTo, mailTestToken}, {"", mailTestTo, mailTestToken},
		{"verify", "user@example.invalid\r\nCc: another@example.invalid", mailTestToken},
		{"reset", "Alice <user@example.invalid>", mailTestToken},
		{"verify", mailTestTo, mailTestToken + "&other=bad"},
		{"reset", mailTestTo, strings.ToUpper(mailTestToken)},
		{"reset", mailTestTo, "short"},
	} {
		if raw, ok := m.message(x.kind, x.to, x.token); ok || raw != "" {
			t.Fatal("invalid template inputs accepted")
		}
	}
}

func checkAuthMail(t *testing.T, raw, kind string) {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal("bad MIME message")
	}
	if msg.Header.Get("From") != mailTestFrom || msg.Header.Get("To") != mailTestTo ||
		msg.Header.Get("Bcc") != "" || msg.Header.Get("Content-Transfer-Encoding") != "base64" ||
		msg.Header.Get("Content-Type") != "text/plain; charset=UTF-8" {
		t.Fatal("unexpected message headers")
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	want := "Подтвердите адрес почты BLACK CODEX DIALOG"
	if kind == "reset" {
		want = "Сброс пароля BLACK CODEX DIALOG"
	}
	if err != nil || subject != want {
		t.Fatal("bad UTF-8 subject")
	}
	body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, msg.Body))
	if err != nil {
		t.Fatal("bad MIME body")
	}
	expected := mailTestProfile().origin + "/#dialog-auth=" + kind + "&token=" + mailTestToken
	if strings.Count(string(body), expected) != 1 || strings.Count(string(body), "https://") != 1 {
		t.Fatal("link does not match canonical origin and fragment")
	}
	u, err := url.Parse(expected)
	if err != nil || u.RawQuery != "" || u.Path != "/" || !strings.Contains(u.Fragment, mailTestToken) {
		t.Fatal("token must only appear in the client-side fragment")
	}
}

func makeAuthMailTestCert(t *testing.T, host string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal("test TLS setup")
	}
	// A self-signed test trust anchor is installed ONLY in this injected pool.
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host},
		DNSNames: []string{host}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true, IsCA: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal("cert creation")
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal("cert parse")
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

type mailSinkOptions struct {
	mode, tlsHost                                                      string
	noStartTLS, refuseStartTLS, noPlain, rejectData, oldTLS, untrusted bool
	loopback, noAuth, tls12Only                                        bool
}

type mailSinkResult struct {
	plain, secure []string
	body          string
	authenticated bool
	dataAccepted  int
}

// Local fake SMTP protocol server over a memory pipe; no ports, DNS, external
// packets, or real credentials. It records both sides of STARTTLS boundaries.
func authMailSink(t *testing.T, o mailSinkOptions) (*authSMTP, <-chan mailSinkResult) {
	t.Helper()
	if o.tlsHost == "" {
		o.tlsHost = mailTestHost
	}
	cert, roots := makeAuthMailTestCert(t, o.tlsHost)
	if o.untrusted {
		roots = x509.NewCertPool()
	}
	conf := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	if o.tls12Only {
		conf.MaxVersion = tls.VersionTLS12
	}
	if o.oldTLS {
		conf.MinVersion, conf.MaxVersion = tls.VersionTLS11, tls.VersionTLS11
	}
	var cc, sc net.Conn
	var listener net.Listener
	if o.loopback {
		var err error
		listener, err = net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal("local SMTP test listener unavailable")
		}
		t.Cleanup(func() { _ = listener.Close() })
	} else {
		cc, sc = net.Pipe()
		t.Cleanup(func() { _ = cc.Close(); _ = sc.Close() })
	}
	done := make(chan mailSinkResult, 1)
	m := &authSMTP{origin: mailTestProfile().origin, mode: o.mode, host: mailTestHost, port: "465", from: mailTestFrom, username: mailTestUser, password: mailTestPass, roots: roots}
	if o.mode == "starttls" {
		m.port = "587"
	}
	if o.noAuth {
		m.username, m.password = "", ""
	}
	calls := 0
	m.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		calls++
		if calls != 1 || network != "tcp" || addr != net.JoinHostPort(mailTestHost, m.port) {
			return nil, errors.New("unexpected or repeated dial")
		}
		if listener != nil {
			// Rewrite only the test transport's destination, not TLS ServerName.
			return (&net.Dialer{}).DialContext(ctx, "tcp4", listener.Addr().String())
		}
		return cc, nil
	}
	go func() {
		r := mailSinkResult{}
		if listener != nil {
			var err error
			sc, err = listener.Accept()
			if err != nil {
				done <- r
				return
			}
		}
		defer func() { _ = sc.Close(); done <- r }()
		_ = sc.SetDeadline(time.Now().Add(4 * time.Second))
		var active net.Conn = sc
		secure := false
		upgrade := func() bool {
			s := tls.Server(sc, conf)
			if s.Handshake() != nil {
				return false
			}
			active, secure = s, true
			return true
		}
		if o.mode == "implicit-tls" && !upgrade() {
			return
		}
		write := func(s string) bool { _, err := io.WriteString(active, s+"\r\n"); return err == nil }
		if !write("220 test sink") {
			return
		}
		reader := bufio.NewReader(active)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			if secure {
				r.secure = append(r.secure, line)
			} else {
				r.plain = append(r.plain, line)
			}
			switch {
			case strings.HasPrefix(line, "EHLO "):
				if !secure {
					// Even when a malicious plaintext relay also advertises
					// AUTH, the client must issue only STARTTLS or close.
					if o.noStartTLS {
						if !write("250-test sink\r\n250 AUTH PLAIN") {
							return
						}
					} else if !write("250-test sink\r\n250-AUTH PLAIN\r\n250 STARTTLS") {
						return
					}
				} else {
					mech := "PLAIN"
					if o.noPlain {
						mech = "LOGIN"
					}
					if !write("250-test sink\r\n250 AUTH " + mech) {
						return
					}
				}
			case line == "STARTTLS":
				if o.refuseStartTLS {
					_ = write("454 " + mailTestPass)
					return
				}
				if !write("220 ready") || !upgrade() {
					return
				}
				reader = bufio.NewReader(active)
			case strings.HasPrefix(line, "AUTH PLAIN "):
				b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
				r.authenticated = secure && err == nil && string(b) == "\x00"+mailTestUser+"\x00"+mailTestPass
				if !r.authenticated || !write("235 accepted") {
					return
				}
			case strings.HasPrefix(line, "MAIL FROM:") || strings.HasPrefix(line, "RCPT TO:"):
				if !secure || !write("250 accepted") {
					return
				}
			case line == "DATA":
				if !secure || !write("354 input") {
					return
				}
				var body strings.Builder
				for {
					l, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if l == ".\r\n" {
						break
					}
					body.WriteString(l)
				}
				r.body = body.String()
				if o.rejectData {
					_ = write("550 " + mailTestTo + " " + mailTestToken + " " + mailTestPass)
					return
				}
				if write("250 queued") {
					r.dataAccepted++
				}
				// Relay closes immediately after the final DATA ACK. Do not retry
				// a successfully submitted message even if QUIT is impossible.
				return
			default:
				return
			}
		}
	}()
	return m, done
}

func readAuthMailSink(t *testing.T, done <-chan mailSinkResult) mailSinkResult {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("fake SMTP sink did not terminate")
		return mailSinkResult{}
	}
}

func TestAuthMailTLSDelivery(t *testing.T) {
	for _, mode := range []string{"implicit-tls", "starttls"} {
		for _, kind := range []string{"verify", "reset"} {
			t.Run(mode+"-"+kind, func(t *testing.T) {
				m, done := authMailSink(t, mailSinkOptions{mode: mode})
				if err := m.Send(context.Background(), kind, mailTestTo, mailTestToken); err != nil {
					t.Fatal("verified TLS send failed")
				}
				r := readAuthMailSink(t, done)
				if !r.authenticated || r.dataAccepted != 1 {
					t.Fatal("exactly one authenticated DATA expected")
				}
				if mode == "starttls" && strings.Join(r.plain, "|") != "EHLO dialog.example.invalid|STARTTLS" {
					t.Fatal("unexpected plaintext protocol traffic")
				}
				if mode == "implicit-tls" && len(r.plain) != 0 {
					t.Fatal("implicit connection leaked plaintext")
				}
				if !strings.Contains(strings.Join(r.secure, "\n"), "MAIL FROM:<"+mailTestFrom+">") ||
					!strings.Contains(strings.Join(r.secure, "\n"), "RCPT TO:<"+mailTestTo+">") {
					t.Fatal("wrong envelope")
				}
				checkAuthMail(t, r.body, kind)
			})
		}
	}
}

func TestAuthMailLoopbackNoAuth(t *testing.T) {
	for _, mode := range []string{"implicit-tls", "starttls"} {
		t.Run(mode, func(t *testing.T) {
			m, done := authMailSink(t, mailSinkOptions{mode: mode, loopback: true, noAuth: true, noPlain: true, tls12Only: true})
			if err := m.Send(context.Background(), "verify", mailTestTo, mailTestToken); err != nil {
				t.Fatal("TLS loopback delivery failed")
			}
			r := readAuthMailSink(t, done)
			if r.authenticated || r.dataAccepted != 1 || strings.Contains(strings.Join(r.secure, "\n"), "AUTH PLAIN") {
				t.Fatal("no-auth TLS configuration issued credentials or missed DATA")
			}
			checkAuthMail(t, r.body, "verify")
		})
	}
}

func TestAuthMailTLSFailure(t *testing.T) {
	for name, opt := range map[string]mailSinkOptions{
		"wrong-host-implicit": {mode: "implicit-tls", tlsHost: "wrong.example.invalid", loopback: true},
		"wrong-host-starttls": {mode: "starttls", tlsHost: "wrong.example.invalid", loopback: true},
		"untrusted":           {mode: "implicit-tls", untrusted: true, loopback: true},
		"tls11":               {mode: "implicit-tls", oldTLS: true},
		"missing-starttls":    {mode: "starttls", noStartTLS: true},
		"refused-starttls":    {mode: "starttls", refuseStartTLS: true},
		"missing-plain":       {mode: "starttls", noPlain: true},
	} {
		t.Run(name, func(t *testing.T) {
			m, done := authMailSink(t, opt)
			err := m.Send(context.Background(), "verify", mailTestTo, mailTestToken)
			if err != errAuthMailSend {
				t.Fatal("failure must be sanitized")
			}
			r := readAuthMailSink(t, done)
			if r.authenticated || r.dataAccepted != 0 || r.body != "" ||
				strings.Contains(strings.Join(append(r.plain, r.secure...), " "), "MAIL FROM:") {
				t.Fatal("failed TLS/auth allowed message transmission")
			}
			plain := strings.Join(r.plain, "\n")
			if strings.Contains(plain, "AUTH") || strings.Contains(plain, mailTestTo) || strings.Contains(plain, mailTestPass) {
				t.Fatal("plaintext credential/recipient leak")
			}
		})
	}
}

func TestAuthMailGenericErrorsAndDeadlines(t *testing.T) {
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(prev)
	m, done := authMailSink(t, mailSinkOptions{mode: "implicit-tls", rejectData: true})
	if err := m.Send(context.Background(), "reset", mailTestTo, mailTestToken); err != errAuthMailSend {
		t.Fatal("relay error not sanitized")
	}
	r := readAuthMailSink(t, done)
	if r.dataAccepted != 0 {
		t.Fatal("unexpected acceptance")
	}
	if logs.Len() != 0 {
		t.Fatal("mail adapter wrote a log")
	}
	attempts := 0
	m.dial = func(context.Context, string, string) (net.Conn, error) {
		attempts++
		return nil, errors.New(mailTestTo + mailTestToken + mailTestPass)
	}
	if err := m.Send(context.Background(), "reset", mailTestTo, mailTestToken); err != errAuthMailSend || attempts != 1 {
		t.Fatal("unavailable relay must fail once without raw errors")
	}
	if err := m.Send(context.Background(), "reset", "bad@bad\r\n", mailTestToken); err != errAuthMailSend || attempts != 1 {
		t.Fatal("bad recipient dialed relay")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.Send(ctx, "reset", mailTestTo, mailTestToken); err != errAuthMailSend || attempts != 1 {
		t.Fatal("canceled context dialed relay")
	}
	// A peer that never sends its greeting cannot hold the mail queue forever.
	c, s := net.Pipe()
	defer s.Close()
	m.mode = "starttls"
	m.dial = func(context.Context, string, string) (net.Conn, error) { return c, nil }
	ctx, cancel = context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := m.Send(ctx, "verify", mailTestTo, mailTestToken); err != errAuthMailSend || time.Since(start) > time.Second {
		t.Fatal("SMTP read did not obey request deadline")
	}
	// Without a request deadline, asynchronous cancellation still closes the
	// blocked socket before the transport-wide timeout.
	c2, s2 := net.Pipe()
	defer s2.Close()
	m.dial = func(context.Context, string, string) (net.Conn, error) { return c2, nil }
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	go func() { time.Sleep(40 * time.Millisecond); cancel() }()
	start = time.Now()
	if err := m.Send(ctx, "reset", mailTestTo, mailTestToken); err != errAuthMailSend || time.Since(start) > time.Second {
		t.Fatal("SMTP read did not obey cancellation")
	}
	if logs.Len() != 0 {
		t.Fatal("mail adapter wrote a log")
	}
}
