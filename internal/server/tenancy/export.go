package tenancy

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"time"

	"github.com/crmf/crmf/internal/privateprojection"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ProjectionDescriptor is public operational metadata, never role passwords.
type ProjectionDescriptor struct {
	File      string      `json:"file"`
	TenantIDs []uuid.UUID `json:"tenant_ids"`
}

// ProjectNativeCredentials is an isolated operator capability, NOT an HTTP
// tenant selector. Only explicitly selected ready/live tenants are projected;
// pins come from control metadata, passwords from the initialized native store.
// No listing-all, creation, adoption, rotation or writable global runtime mount.
func ProjectNativeCredentials(ctx context.Context, connection string, source *NativeFiles, ids []uuid.UUID, directory string) (ProjectionDescriptor, error) {
	var zero ProjectionDescriptor
	if runtime.GOOS != "linux" || ctx.Err() != nil || source == nil || len(ids) == 0 || len(ids) > 100 || !filepath.IsAbs(directory) {
		return zero, ErrInvalid
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			return zero, ErrInvalid
		}
		seen[id] = true
	}
	if source.check() != nil {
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
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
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
	if tx.QueryRow(ctx, "SELECT current_user='crmf_migrator' AND current_database()='crmf_control' AND NOT rolsuper FROM pg_roles WHERE rolname=current_user").Scan(&allowed) != nil || !allowed {
		return zero, ErrUnavailable
	}
	q := control.New(tx)
	rows := make([]projectedCredential, 0, len(ids))
	for _, id := range ids {
		row, err := q.RuntimeTenant(ctx, pgID(id))
		if err != nil || !ValidSlug(row.Slug) || row.SchemaName != "t_"+row.Slug || row.DbRole != "r_"+row.Slug || !versionPattern.MatchString(row.SecretVersion) {
			return zero, ErrUnavailable
		}
		secret, err := source.Get(ctx, id, row.Slug, row.SecretVersion)
		if err != nil {
			return zero, ErrUnavailable
		}
		rows = append(rows, projectedCredential{TenantID: id, Slug: row.Slug, Version: secret.Version, Password: secret.Password})
	}
	data, err := json.Marshal(rows)
	if err != nil || len(data) > 65536 {
		return zero, ErrUnavailable
	}
	defer clear(data)
	if privateprojection.Publish(ctx, directory, "tenant-credentials.json", data) != nil {
		return zero, ErrUnavailable
	}
	for _, id := range ids {
		if q.AuditTenantProvisioning(ctx, control.AuditTenantProvisioningParams{TenantID: pgID(id), Action: "tenant.credentials_projected", Target: pgtype.Text{String: id.String(), Valid: true}, Source: "operator_cli"}) != nil {
			return zero, ErrUnavailable
		}
	}
	if tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return ProjectionDescriptor{File: filepath.Join(directory, "tenant-credentials.json"), TenantIDs: append([]uuid.UUID{}, ids...)}, nil
}
