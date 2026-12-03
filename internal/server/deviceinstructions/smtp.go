// Package deviceinstructions sends installation instructions, never ERP secrets.
package deviceinstructions

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/google/uuid"
)

var ErrDelivery = errors.New("device instructions delivery unconfirmed; do not recreate the device")

type Recipients func(context.Context, uuid.UUID, uuid.UUID, bool) ([]string, []string, error)
type Config struct {
	Host, From, User, Password string
	Port                       int
}

func (Config) String() string   { return "[redacted device SMTP configuration]" }
func (Config) GoString() string { return "[redacted device SMTP configuration]" }

type Sender struct {
	config     Config
	recipients Recipients
}

func address(v string) bool {
	a, e := mail.ParseAddress(v)
	return e == nil && a.Address == v && a.Name == "" && !strings.ContainsAny(v, "\r\n") && len(v) <= 254
}
func New(c Config, r Recipients) (*Sender, error) {
	if c.Host == "" || strings.ContainsAny(c.Host, " /\\\r\n") || c.Port < 1 || c.Port > 65535 || !address(c.From) || c.User == "" || len(c.User) > 254 || c.Password == "" || len(c.Password) > 1024 || r == nil {
		return nil, ErrDelivery
	}
	return &Sender{c, r}, nil
}
func body(in app.DeviceInstructions, from string, to, cc []string) ([]byte, error) {
	sourceBound := in.Profile.Schema == 2 && in.Profile.SourceStore != nil && *in.Profile.SourceStore > 0
	legacy := in.Profile.Schema == 1 && in.Profile.SourceStore == nil
	if (!legacy && !sourceBound) || len(in.Code) != 8 || strings.Trim(in.Code, "ABCDEFGHJKLMNPQRSTUVWXYZ23456789") != "" || in.ExpiresAt.IsZero() || len(to) == 0 || len(to)+len(cc) > 32 || !address(from) {
		return nil, ErrDelivery
	}
	for _, email := range append(append([]string{}, to...), cc...) {
		if !address(email) {
			return nil, ErrDelivery
		}
	}
	for _, v := range []string{in.Profile.DeviceName, in.Profile.StoreName, in.Profile.NetworkName, in.Profile.DownloadURL} {
		if strings.ContainsAny(v, "\r\n\x00") {
			return nil, ErrDelivery
		}
	}
	text := "From: " + from + "\r\nTo: " + strings.Join(to, ", ") + "\r\n"
	if len(cc) > 0 {
		text += "Cc: " + strings.Join(cc, ", ") + "\r\n"
	}
	text += "Subject: CRMF - Instalacao do agente\r\nMIME-Version: 1.0\r\n"
	distribution := "Instalacao assistida: solicite o tecnico autorizado. Nao ha instalador disponivel para download."
	if in.Profile.DownloadURL != "" {
		distribution = "Instalador: " + in.Profile.DownloadURL
	}
	instructions := fmt.Sprintf("Rede: %s\r\nLoja: %s\r\nDispositivo: %s\r\n\r\n%s\r\nCodigo de pareamento de uso unico: %s\r\nValidade (UTC): %s\r\n\r\nO perfil nao secreto deste dispositivo segue no arquivo JSON anexo.\r\nO tecnico deve conferir a versao instalada e o destino antes de configurar e parear.\r\nNunca envie a senha do ERP por e-mail. Este e-mail nao confirma instalacao nem coleta.\r\n", in.Profile.NetworkName, in.Profile.StoreName, in.Profile.DeviceName, distribution, in.Code, in.ExpiresAt.UTC().Format(time.RFC3339))
	var content bytes.Buffer
	writer := multipart.NewWriter(&content)
	profile, e := json.Marshal(in.Profile)
	if e != nil {
		return nil, ErrDelivery
	}
	for _, part := range []struct {
		kind, disposition string
		data              []byte
	}{
		{"text/plain; charset=UTF-8", "inline", []byte(instructions)},
		{"application/json", "attachment; filename=crmf-device-profile.json", profile},
	} {
		header := textproto.MIMEHeader{"Content-Type": {part.kind}, "Content-Disposition": {part.disposition}, "Content-Transfer-Encoding": {"base64"}}
		output, e := writer.CreatePart(header)
		if e != nil {
			return nil, ErrDelivery
		}
		encoded := base64.StdEncoding.EncodeToString(part.data)
		for len(encoded) > 0 {
			n := 76
			if len(encoded) < n {
				n = len(encoded)
			}
			if _, e = output.Write([]byte(encoded[:n] + "\r\n")); e != nil {
				return nil, ErrDelivery
			}
			encoded = encoded[n:]
		}
	}
	if writer.Close() != nil {
		return nil, ErrDelivery
	}
	text += "Content-Type: multipart/mixed; boundary=" + writer.Boundary() + "\r\n\r\n"
	return append([]byte(text), content.Bytes()...), nil
}
func (s *Sender) SendDeviceInstructions(ctx context.Context, in app.DeviceInstructions) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	to, cc, e := s.recipients(ctx, in.Profile.TenantID, in.Profile.StoreID, in.CopyNetwork)
	if e != nil {
		return ErrDelivery
	}
	message, e := body(in, s.config.From, to, cc)
	if e != nil {
		return e
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, e := dialer.DialContext(ctx, "tcp", net.JoinHostPort(s.config.Host, strconv.Itoa(s.config.Port)))
	if e != nil {
		return ErrDelivery
	}
	defer func() { _ = conn.Close() }()
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return ErrDelivery
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	client, e := smtp.NewClient(conn, s.config.Host)
	if e != nil {
		return ErrDelivery
	}
	defer func() { _ = client.Close() }()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return ErrDelivery
	}
	if client.StartTLS(&tls.Config{ServerName: s.config.Host, MinVersion: tls.VersionTLS12}) != nil {
		return ErrDelivery
	}
	if client.Auth(smtp.PlainAuth("", s.config.User, s.config.Password, s.config.Host)) != nil || client.Mail(s.config.From) != nil {
		return ErrDelivery
	}
	for _, email := range append(append([]string{}, to...), cc...) {
		if client.Rcpt(email) != nil {
			return ErrDelivery
		}
	}
	writer, e := client.Data()
	if e != nil {
		return ErrDelivery
	}
	_, we := writer.Write(message)
	ce := writer.Close()
	if we != nil || ce != nil {
		return ErrDelivery
	}
	// A successful DATA acknowledgement confirms provider acceptance, not inbox delivery.
	_ = client.Quit()
	return nil
}
