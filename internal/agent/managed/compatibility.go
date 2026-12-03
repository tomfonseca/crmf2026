package managed

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"path/filepath"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/google/uuid"
)

func readOnlyState(root string) (*sql.DB, error) {
	if !filepath.IsAbs(root) || privatefs.Check(root) != nil {
		return nil, ErrState
	}
	path := filepath.Join(root, "state.db")
	if privatefs.Check(path) != nil {
		return nil, ErrState
	}
	uriPath := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" {
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath, RawQuery: "mode=ro"}
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return nil, ErrState
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// CheckUpdateCompatibility inspects existing public configuration and actual
// schemas only. No lease adoption, key/password access, schema migration or repair.
// The native controller checks again AFTER clean stop, before changing selection.
func CheckUpdateCompatibility(ctx context.Context, root string, installation uuid.UUID) (err error) {
	if installation == uuid.Nil {
		return ErrState
	}
	raw, e := readPrivate(filepath.Join(root, "config.json"), 4096)
	if e != nil || !exact(raw, "schema_version", "installation_id", "origin", "source", "interval_seconds", "expected_tenant_id", "expected_store_id") {
		return ErrState
	}
	var cfg Config
	if json.Unmarshal(raw, &cfg) != nil || cfg.Version != 1 || cfg.InstallationID != installation || !validProfile(cfg.Profile) {
		return ErrState
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if _, e = source.ReadConfig(bytes.NewReader(fields["source"])); e != nil {
		return ErrState
	}
	db, e := readOnlyState(root)
	if e != nil {
		return ErrState
	}
	defer func() {
		if db.Close() != nil {
			err = ErrState
		}
	}()
	var version, count int
	var phase string
	if db.QueryRowContext(ctx, `SELECT count(*) FROM installation`).Scan(&count) != nil || count != 1 || db.QueryRowContext(ctx, `SELECT version,phase FROM installation WHERE singleton=1`).Scan(&version, &phase) != nil || version != 1 || phase != "paired" {
		return ErrState
	}
	local, e := readOnlyState(filepath.Join(root, "spool"))
	if e != nil {
		return ErrState
	}
	defer func() {
		if local.Close() != nil {
			err = ErrState
		}
	}()
	var sourceStore int32
	var format string
	if local.QueryRowContext(ctx, `SELECT count(*) FROM identity`).Scan(&count) != nil || count != 1 || local.QueryRowContext(ctx, `SELECT version,source_store,format FROM identity`).Scan(&version, &sourceStore, &format) != nil || version < 1 || version > 3 || sourceStore != cfg.Source.SourceStore || format != spool.Format {
		return ErrState
	}
	return nil
}
