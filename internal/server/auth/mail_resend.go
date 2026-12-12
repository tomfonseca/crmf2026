package auth

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/server/config"
)

const resendHost = "smtp.resend.com"

type ResendMailer struct {
	from, tenantOrigin, platformOrigin, key string
}

func (ResendMailer) String() string   { return "[redacted Resend mailer]" }
func (ResendMailer) GoString() string { return "[redacted Resend mailer]" }

func resendRecipient(v string) bool {
	if v == "" || len(v) > 254 || strings.IndexFunc(v, func(r rune) bool { return r <= ' ' || r >= 127 }) >= 0 {
		return false
	}
	addr, err := mail.ParseAddress(v)
	_, domain, _ := strings.Cut(v, "@")
	return err == nil && addr.Name == "" && addr.Address == v && strings.Count(v, "@") == 1 &&
		strings.Contains(domain, ".") && !strings.HasSuffix(strings.ToLower(domain), ".invalid")
}

func NewResendMailer(from, tenantOrigin, platformOrigin, key string) (*ResendMailer, error) {
	if !resendRecipient(from) || !config.ValidOrigin(tenantOrigin, false) || !config.ValidOrigin(platformOrigin, false) || tenantOrigin == platformOrigin ||
		!strings.HasPrefix(key, "re_") || len(key) <= 3 || len(key) > 1024 || strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") != "" {
		return nil, ErrInvalidMail
	}
	return &ResendMailer{from: from, tenantOrigin: tenantOrigin, platformOrigin: platformOrigin, key: key}, nil
}

func (m *ResendMailer) message(n MailNotice) ([]byte, error) {
	if n.Kind != PasswordResetMail || !resendRecipient(n.To) {
		return nil, ErrInvalidMail
	}
	data, text, html, err := renderMail(n, m.tenantOrigin, m.platformOrigin)
	if err != nil {
		return nil, err
	}
	var message bytes.Buffer
	parts := multipart.NewWriter(&message)
	_, _ = fmt.Fprintf(&message, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n",
		(&mail.Address{Name: "CRMF", Address: m.from}).String(), (&mail.Address{Address: n.To}).String(),
		mime.QEncoding.Encode("UTF-8", data.Subject), time.Now().UTC().Format(time.RFC1123Z),
		mime.FormatMediaType("multipart/alternative", map[string]string{"boundary": parts.Boundary()}))
	for _, part := range []struct{ kind, body string }{{"text/plain", text}, {"text/html", html}} {
		p, err := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {part.kind + "; charset=UTF-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, ErrMailDelivery
		}
		w := quotedprintable.NewWriter(p)
		if _, err := w.Write([]byte(part.body)); err != nil || w.Close() != nil {
			return nil, ErrMailDelivery
		}
	}
	if parts.Close() != nil {
		return nil, ErrMailDelivery
	}
	return message.Bytes(), nil
}

func (m *ResendMailer) Send(ctx context.Context, n MailNotice) error {
	message, err := m.message(n)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dialer := net.Dialer{Timeout: 3 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", resendHost+":587")
	if err != nil {
		return ErrMailDelivery
	}
	defer func() { _ = conn.Close() }()
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return ErrMailDelivery
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	return m.submit(conn, n.To, message, &tls.Config{ServerName: resendHost, MinVersion: tls.VersionTLS12})
}

func (m *ResendMailer) submit(conn net.Conn, to string, message []byte, tlsConfig *tls.Config) error {
	client, err := smtp.NewClient(conn, resendHost)
	if err != nil {
		return ErrMailDelivery
	}
	defer func() { _ = client.Close() }()
	if ok, _ := client.Extension("STARTTLS"); !ok || client.StartTLS(tlsConfig) != nil {
		return ErrMailDelivery
	}
	if client.Auth(smtp.PlainAuth("", "resend", m.key, resendHost)) != nil || client.Mail(m.from) != nil || client.Rcpt(to) != nil {
		return ErrMailDelivery
	}
	writer, err := client.Data()
	if err != nil {
		return ErrMailDelivery
	}
	if _, err := writer.Write(message); err != nil || writer.Close() != nil {
		return ErrMailDelivery
	}
	// DATA accepted by the provider does not attest to inbox delivery.
	return nil
}
