package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"time"

	authdb "github.com/crmf/crmf/internal/server/db/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ProductionKeyDescriptor contains ONLY public pins, never encryption material.
type ProductionKeyDescriptor struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	KeyFile string `json:"key_file"`
}

// InitializeProductionKey is an isolated operator capability. The database must
// have NO auth state and the output directory must be NEW under a private parent.
// Filesystem/commit failures are uncertain writes: preserve all material and
// inspect/recover. Never repeat against another path to replace a missing key.
func InitializeProductionKey(ctx context.Context, connection, directory string) (ProductionKeyDescriptor, error) {
	var zero ProductionKeyDescriptor
	if runtime.GOOS != "linux" || !filepath.IsAbs(directory) || ctx.Err() != nil {
		return zero, ErrUnavailable
	}
	if _, err := os.Lstat(directory); !os.IsNotExist(err) {
		return zero, ErrUnavailable
	}
	parent := filepath.Dir(directory)
	info, err := os.Lstat(parent)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return zero, ErrUnavailable
	}
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil || resolved != filepath.Clean(parent) {
		return zero, ErrUnavailable
	}
	conn, err := pgx.Connect(ctx, connection)
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(cleanup)
	}()
	var privileged bool
	if conn.QueryRow(ctx, "SELECT current_user='crmf_migrator'").Scan(&privileged) != nil || !privileged {
		return zero, ErrUnavailable
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, "SET LOCAL statement_timeout='20s'; SET LOCAL lock_timeout='1s'"); err != nil {
		return zero, ErrUnavailable
	}
	raw := make([]byte, 32)
	defer clear(raw)
	if _, err = rand.Read(raw); err != nil {
		return zero, ErrUnavailable
	}
	version, err := uuid.NewRandom()
	if err != nil {
		return zero, ErrUnavailable
	}
	digest := sha256.Sum256(raw)
	descriptor := ProductionKeyDescriptor{Version: version.String(), SHA256: hex.EncodeToString(digest[:]), KeyFile: filepath.Join(directory, "auth-key.json")}
	if err = authdb.New(tx).InitializeProductionKey(ctx, authdb.InitializeProductionKeyParams{KeyVersion: pgtype.UUID{Bytes: version, Valid: true}, KeySha256: descriptor.SHA256}); err != nil {
		return zero, ErrUnavailable
	}
	// The SQL guard holds bootstrap/state locks through filesystem publication.
	if os.Mkdir(directory, 0700) != nil {
		return zero, ErrUnavailable
	}
	data, err := json.Marshal(map[string]string{"purpose": "crmf-auth-mfa-v1", "version": descriptor.Version, "key": base64.StdEncoding.EncodeToString(raw)})
	if err != nil {
		return zero, ErrUnavailable
	}
	defer clear(data)
	f, err := os.CreateTemp(directory, ".auth-key-pending-*")
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()
	if f.Chmod(0400) != nil {
		return zero, ErrUnavailable
	}
	if _, err = f.Write(data); err != nil {
		return zero, ErrUnavailable
	}
	if f.Sync() != nil || f.Close() != nil {
		return zero, ErrUnavailable
	}
	if os.Link(f.Name(), descriptor.KeyFile) != nil {
		return zero, ErrUnavailable
	}
	if os.Remove(f.Name()) != nil {
		return zero, ErrUnavailable
	}
	for _, path := range []string{directory, parent} {
		dir, err := os.Open(path)
		if err != nil {
			return zero, ErrUnavailable
		}
		err = dir.Sync()
		_ = dir.Close()
		if err != nil {
			return zero, ErrUnavailable
		}
	}
	if ctx.Err() != nil || tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return descriptor, nil
}

// VerifyProductionKey binds native runtime configuration to the immutable DB pin.
// Missing/mismatched pins fail startup; legacy Vault/DEV paths are unchanged.
func (s *Service) VerifyProductionKey(ctx context.Context, version, digest string) error {
	if ctx.Err() != nil || s == nil {
		return ErrUnavailable
	}
	pin, err := authdb.New(s.pool).ProductionKeyPin(ctx)
	if err != nil || !pin.KeyVersion.Valid || uuid.UUID(pin.KeyVersion.Bytes).String() != version || pin.KeySha256 != digest {
		return ErrUnavailable
	}
	return nil
}
