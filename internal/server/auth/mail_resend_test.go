package auth

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func testResendMailer(t *testing.T) *ResendMailer {
	t.Helper()
	m, err := NewResendMailer("no-reply@crmf.example", "https://dash.crmf.example", "https://qg.crmf.example", "re_synthetic")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestResendPasswordResetMIME(t *testing.T) {
	m := testResendMailer(t)
	for realm, prefix := range map[Realm]string{Tenant: "https://dash.crmf.example/login", Platform: "https://qg.crmf.example"} {
		notice := MailNotice{To: "user@crmf.example", Kind: PasswordResetMail, Realm: realm, Token: strings.Repeat("A", 43)}
		payload, err := m.message(notice)
		if err != nil {
			t.Fatal(err)
		}
		msg, err := mail.ReadMessage(bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		kind, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
		if err != nil || kind != "multipart/alternative" || bytes.Contains(payload, []byte(m.key)) {
			t.Fatal("unexpected message format or credential exposure")
		}
		r := multipart.NewReader(msg.Body, params["boundary"])
		for _, want := range []string{"text/plain", "text/html"} {
			p, err := r.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(p)
			if err != nil || !strings.HasPrefix(p.Header.Get("Content-Type"), want+";") || !strings.Contains(string(body), prefix+"/nova-senha#token="+notice.Token) {
				t.Fatal("missing realm-scoped reset link in MIME part")
			}
		}
		if _, err := r.NextPart(); err != io.EOF {
			t.Fatal("unexpected extra MIME part")
		}
		notice.Kind = InviteMail
		if _, err := m.message(notice); err == nil {
			t.Fatal("delivery extended to invitation")
		}
		notice.Kind, notice.To = PasswordResetMail, "fixture@example.invalid"
		if _, err := m.message(notice); err == nil {
			t.Fatal("disposable recipient can reach Resend")
		}
	}
}

func TestResendSMTP(t *testing.T) {
	certServer := httptest.NewTLSServer(nil)
	defer certServer.Close()
	for _, mode := range []string{"no-starttls", "untrusted", "accept", "reject-data"} {
		t.Run(mode, func(t *testing.T) {
			peer, client := net.Pipe()
			defer client.Close()
			for _, c := range []net.Conn{peer, client} {
				if err := c.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan error, 1)
			go func() {
				defer peer.Close()
				done <- serveResendSMTP(peer, certServer.TLS, mode)
			}()
			roots := x509.NewCertPool()
			if mode != "untrusted" {
				roots.AddCert(certServer.Certificate())
			}
			m := testResendMailer(t)
			err := m.submit(client, "user@crmf.example", []byte("synthetic body\r\n"), &tls.Config{RootCAs: roots, ServerName: "example.com", MinVersion: tls.VersionTLS12})
			if (mode == "accept" && err != nil) || (mode != "accept" && err != ErrMailDelivery) {
				t.Fatalf("unexpected submission outcome: %v", err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func serveResendSMTP(conn net.Conn, cfg *tls.Config, mode string) error {
	r := textproto.NewReader(bufio.NewReader(conn))
	step := func(expect, response string) error {
		line, err := r.ReadLine()
		if err != nil || !strings.HasPrefix(line, expect) {
			return fmt.Errorf("expected SMTP step %s: %w", expect, err)
		}
		_, err = io.WriteString(conn, response)
		return err
	}
	if _, err := io.WriteString(conn, "220 test\r\n"); err != nil {
		return err
	}
	if mode == "no-starttls" {
		if err := step("EHLO ", "250-test\r\n250 AUTH PLAIN\r\n"); err != nil {
			return err
		}
		if _, err := r.ReadLine(); err != io.EOF {
			return fmt.Errorf("connection not closed without STARTTLS")
		}
		return nil
	}
	if err := step("EHLO ", "250-test\r\n250 STARTTLS\r\n"); err != nil {
		return err
	}
	if err := step("STARTTLS", "220 go ahead\r\n"); err != nil {
		return err
	}
	secured := tls.Server(conn, cfg.Clone())
	if err := secured.Handshake(); err != nil || mode == "untrusted" {
		if mode == "untrusted" && err != nil {
			return nil
		}
		return fmt.Errorf("unexpected TLS result: %v", err)
	}
	conn = secured
	r = textproto.NewReader(bufio.NewReader(conn))
	for _, pair := range [][2]string{
		{"EHLO ", "250-test\r\n250 AUTH PLAIN\r\n"},
		{"AUTH PLAIN AHJlc2VuZAByZV9zeW50aGV0aWM=", "235 authed\r\n"},
		{"MAIL FROM:<no-reply@crmf.example>", "250 sender\r\n"},
		{"RCPT TO:<user@crmf.example>", "250 recipient\r\n"},
		{"DATA", "354 send data\r\n"},
	} {
		if err := step(pair[0], pair[1]); err != nil {
			return err
		}
	}
	body, err := r.ReadDotBytes()
	if err != nil || string(body) != "synthetic body\n" {
		return fmt.Errorf("unexpected SMTP message")
	}
	if mode == "reject-data" {
		_, err = io.WriteString(conn, "550 rejected\r\n")
	} else {
		_, err = io.WriteString(conn, "250 queued\r\n")
	}
	return err
}
