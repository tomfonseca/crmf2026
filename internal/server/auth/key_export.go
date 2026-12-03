package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"runtime"
	"time"

	"github.com/crmf/crmf/internal/privateprojection"
	"github.com/crmf/crmf/internal/server/config"
	authdb "github.com/crmf/crmf/internal/server/db/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ProjectProductionKey copies only the original DB-pinned native master key to
// a NEW runtime-owned private file. It never creates/rotates a key or adopts DEV.
// The operator must mount only that file read-only, never the master directory.
func ProjectProductionKey(ctx context.Context, connection, source, directory string) (ProductionKeyDescriptor, error) {
	var zero ProductionKeyDescriptor
	if runtime.GOOS != "linux" || ctx.Err() != nil || !filepath.IsAbs(source) || !filepath.IsAbs(directory) {
		return zero, ErrUnavailable
	}
	conn, err := pgx.Connect(ctx, connection)
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(c)
	}()
	tx, err := conn.Begin(ctx)
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(c)
	}()
	if _, err = tx.Exec(ctx, "SET LOCAL statement_timeout='20s'; SET LOCAL lock_timeout='5s'"); err != nil {
		return zero, ErrUnavailable
	}
	var allowed bool
	if tx.QueryRow(ctx, "SELECT current_user='crmf_migrator' AND NOT rolsuper FROM pg_roles WHERE rolname=current_user").Scan(&allowed) != nil || !allowed {
		return zero, ErrUnavailable
	}
	pin, err := authdb.New(tx).ProductionKeyPin(ctx)
	if err != nil || !pin.KeyVersion.Valid {
		return zero, ErrUnavailable
	}
	descriptor := ProductionKeyDescriptor{Version: uuid.UUID(pin.KeyVersion.Bytes).String(), SHA256: pin.KeySha256, KeyFile: filepath.Join(directory, "auth-key.json")}
	key, err := loadProjectedMFAKey(ctx, config.Auth{KeyProjectionFile: source, KeyVersion: descriptor.Version, KeySHA256: descriptor.SHA256})
	if err != nil {
		return zero, ErrUnavailable
	}
	defer clear(key)
	data, err := json.Marshal(map[string]string{"purpose": "crmf-auth-mfa-v1", "version": descriptor.Version, "key": base64.StdEncoding.EncodeToString(key)})
	if err != nil {
		return zero, ErrUnavailable
	}
	defer clear(data)
	if privateprojection.Publish(ctx, directory, "auth-key.json", data) != nil {
		return zero, ErrUnavailable
	}
	if err = authdb.New(tx).AuditProductionKeyProjection(ctx, descriptor.Version); err != nil {
		return zero, ErrUnavailable
	}
	if tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return descriptor, nil
}
