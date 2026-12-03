package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/deviceinstructions"
)

// Follows the existing read-only runtime projection convention. It never reads
// the operator custody directory or creates/rotates a credential.
func deviceMail(engine *auth.Engine, lookup func(string) string) (*deviceinstructions.Sender, error) {
	keys := []string{"CRMF_DEVICE_SMTP_HOST", "CRMF_DEVICE_SMTP_PORT", "CRMF_DEVICE_SMTP_FROM", "CRMF_DEVICE_SMTP_USER", "CRMF_DEVICE_SMTP_PASSWORD_FILE"}
	values := make([]string, len(keys))
	configured := 0
	for i, key := range keys {
		values[i] = lookup(key)
		if values[i] != "" {
			configured++
		}
	}
	if configured == 0 {
		return nil, nil
	}
	invalid := errors.New("device SMTP projection unavailable")
	if configured != len(keys) || engine == nil || !filepath.IsAbs(values[4]) {
		return nil, invalid
	}
	port, e := strconv.Atoi(values[1])
	if e != nil {
		return nil, invalid
	}
	info, e := os.Lstat(values[4])
	if e != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 1024 || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return nil, invalid
	}
	file, e := os.Open(values[4])
	if e != nil {
		return nil, invalid
	}
	defer func() { _ = file.Close() }()
	opened, e := file.Stat()
	if e != nil || !os.SameFile(info, opened) {
		return nil, invalid
	}
	password, e := io.ReadAll(io.LimitReader(file, 1025))
	defer clear(password)
	if e != nil || len(password) < 1 || len(password) > 1024 || strings.ContainsAny(string(password), "\x00\r\n") {
		return nil, invalid
	}
	return deviceinstructions.New(deviceinstructions.Config{Host: values[0], Port: port, From: values[2], User: values[3], Password: string(password)}, engine.DeviceInstructionRecipients)
}
