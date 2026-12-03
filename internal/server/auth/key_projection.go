package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime"

	"github.com/crmf/crmf/internal/server/config"
)

// The writer is a separate privileged operator. This reader never creates,
// repairs, rotates or falls back on missing/corrupt material. Deployment must
// bind-mount only this version's projection read-only into the API process.
func loadProjectedMFAKey(ctx context.Context, cfg config.Auth) ([]byte, error) {
	unavailable := errors.New("authentication key projection unavailable; recover original pinned material")
	if runtime.GOOS != "linux" || !config.ValidAuthKeySource(cfg) || cfg.KeyProjectionFile == "" {
		return nil, unavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(cfg.KeyProjectionFile)
	if err != nil || !privateKeyFile(info) {
		return nil, unavailable
	}
	f, err := os.Open(cfg.KeyProjectionFile)
	if err != nil {
		return nil, unavailable
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !privateKeyFile(opened) {
		return nil, unavailable
	}
	data, err := io.ReadAll(io.LimitReader(f, 1025))
	defer clear(data)
	if err != nil || len(data) > 1024 {
		return nil, unavailable
	}
	// Decode fields once: encoding/json's default last-duplicate-wins behavior is
	// unsuitable for a key/purpose/version envelope.
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, unavailable
	}
	values := map[string]string{}
	for decoder.More() {
		token, err = decoder.Token()
		if err != nil {
			return nil, unavailable
		}
		name, ok := token.(string)
		if !ok {
			return nil, unavailable
		}
		if _, duplicate := values[name]; duplicate {
			return nil, unavailable
		}
		switch name {
		case "purpose", "version", "key":
		default:
			return nil, unavailable
		}
		var value string
		if decoder.Decode(&value) != nil {
			return nil, unavailable
		}
		values[name] = value
	}
	token, err = decoder.Token()
	if err != nil || token != json.Delim('}') {
		return nil, unavailable
	}
	var extra any
	if !errors.Is(decoder.Decode(&extra), io.EOF) || len(values) != 3 || values["purpose"] != "crmf-auth-mfa-v1" || values["version"] != cfg.KeyVersion || len(values["key"]) != 44 {
		return nil, unavailable
	}
	key, err := decodeMFAKey(values["key"])
	if err != nil {
		return nil, unavailable
	}
	digest := sha256.Sum256(key)
	expected, err := hex.DecodeString(cfg.KeySHA256)
	if err != nil || subtle.ConstantTimeCompare(digest[:], expected) != 1 {
		clear(key)
		return nil, unavailable
	}
	if err = ctx.Err(); err != nil {
		clear(key)
		return nil, err
	}
	return key, nil
}
func privateKeyFile(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Size() <= 1024 && info.Mode().Perm()&0077 == 0
}
