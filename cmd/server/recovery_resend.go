package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/config"
)

func resendRecovery(engine *auth.Engine, cfg config.Auth, lookup func(string) string) (*auth.RecoveryQueue, error) {
	bad := errors.New("auth-mail with Resend requires a verified sender and a private key projection")
	path := lookup("AUTH_RECOVERY_RESEND_KEY_FILE")
	if !cfg.RecoveryResend || cfg.Development || cfg.RecoveryMailpitURL != "" || !filepath.IsAbs(path) {
		return nil, bad
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() < 1 || info.Size() > 1024 {
		return nil, bad
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, bad
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || opened.Mode().Perm()&0077 != 0 {
		return nil, bad
	}
	key, err := io.ReadAll(io.LimitReader(f, 1025))
	defer clear(key)
	if err != nil {
		return nil, bad
	}
	mailer, err := auth.NewResendMailer(lookup("AUTH_RECOVERY_RESEND_FROM"), cfg.TenantOrigin, cfg.PlatformOrigin, string(key))
	if err != nil {
		return nil, bad
	}
	return auth.NewResendRecovery(engine, mailer)
}
