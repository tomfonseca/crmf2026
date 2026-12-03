// Package devicesigning owns independent native device-session signing custody.
// It never reads MFA/release/device-private keys and never enables HTTP routes.
package devicesigning

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/crmf/crmf/internal/server/config"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const Purpose = "crmf-device-session-signing-v1"
const Filename = "device-signing.json"

var ErrUnavailable = errors.New("device signing custody unavailable; preserve original material and inspect before retry")

func digest(public []byte) string { h := sha256.Sum256(public); return hex.EncodeToString(h[:]) }
func envelope(seed []byte, version string) ([]byte, error) {
	return json.Marshal(map[string]string{"purpose": Purpose, "version": version, "seed": base64.StdEncoding.EncodeToString(seed)})
}
func decode(data []byte, version, publicDigest string) (ed25519.PrivateKey, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	token, e := d.Token()
	if e != nil || token != json.Delim('{') {
		return nil, ErrUnavailable
	}
	fields := map[string]string{}
	for d.More() {
		t, e := d.Token()
		name, ok := t.(string)
		if e != nil || !ok {
			return nil, ErrUnavailable
		}
		if _, dup := fields[name]; dup {
			return nil, ErrUnavailable
		}
		if name != "purpose" && name != "version" && name != "seed" {
			return nil, ErrUnavailable
		}
		var value string
		if d.Decode(&value) != nil {
			return nil, ErrUnavailable
		}
		fields[name] = value
	}
	token, e = d.Token()
	var extra any
	if e != nil || token != json.Delim('}') || !errors.Is(d.Decode(&extra), io.EOF) || len(fields) != 3 || fields["purpose"] != Purpose || fields["version"] != version || len(fields["seed"]) != 44 {
		return nil, ErrUnavailable
	}
	seed, e := base64.StdEncoding.Strict().DecodeString(fields["seed"])
	defer clear(seed)
	if e != nil || len(seed) != 32 || base64.StdEncoding.EncodeToString(seed) != fields["seed"] {
		return nil, ErrUnavailable
	}
	key := ed25519.NewKeyFromSeed(seed)
	if digest(key.Public().(ed25519.PublicKey)) != publicDigest {
		clear(key)
		return nil, ErrUnavailable
	}
	return key, nil
}
func readMaterial(ctx context.Context, path string, uid uint32, version, publicDigest string) (ed25519.PrivateKey, error) {
	if runtime.GOOS != "linux" || ctx.Err() != nil || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, ErrUnavailable
	}
	parent := filepath.Dir(path)
	resolved, e := filepath.EvalSymlinks(parent)
	if e != nil || resolved != parent {
		return nil, ErrUnavailable
	}
	root, e := os.OpenRoot(parent)
	if e != nil {
		return nil, ErrUnavailable
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(path)
	info, e := root.Lstat(name)
	if e != nil || !privateFile(info, uid) {
		return nil, ErrUnavailable
	}
	f, e := root.Open(name)
	if e != nil {
		return nil, ErrUnavailable
	}
	defer func() { _ = f.Close() }()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(info, opened) || !privateFile(opened, uid) {
		return nil, ErrUnavailable
	}
	data, e := io.ReadAll(io.LimitReader(f, 1025))
	defer clear(data)
	if e != nil || len(data) > 1024 || ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	key, e := decode(data, version, publicDigest)
	if ctx.Err() != nil {
		clear(key)
		return nil, ErrUnavailable
	}
	return key, e
}

// LoadRuntime returns fresh material only after file/config/immutable DB pin
// agreement under the restricted core role. Caller must clear its returned copy.
func LoadRuntime(ctx context.Context, db *pgxpool.Pool, c config.DeviceSigning) (ed25519.PrivateKey, error) {
	if runtime.GOOS != "linux" || os.Geteuid() != 65532 || !config.ValidDeviceSigning(c) || db == nil || ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	var allowed bool
	if db.QueryRow(ctx, "SELECT current_user='crmf_core' AND NOT(rolsuper OR rolcreatedb OR rolcreaterole OR rolinherit OR rolbypassrls) AND NOT EXISTS(SELECT 1 FROM pg_auth_members WHERE member=pg_roles.oid) FROM pg_roles WHERE rolname=current_user").Scan(&allowed) != nil || !allowed {
		return nil, ErrUnavailable
	}
	pin, e := control.New(db).DeviceSigningPin(ctx)
	if e != nil || !pin.KeyVersion.Valid || uuid.UUID(pin.KeyVersion.Bytes).String() != c.Version || len(pin.PublicKey) != 32 || digest(pin.PublicKey) != c.PublicSHA256 {
		return nil, ErrUnavailable
	}
	return readMaterial(ctx, c.ProjectionFile, 65532, c.Version, c.PublicSHA256)
}
