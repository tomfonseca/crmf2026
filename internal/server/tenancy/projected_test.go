package tenancy

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/google/uuid"
)

func TestProjectedCredentialsArePinnedAndReadOnly(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()
	credential, err := newCredential(id)
	if err != nil {
		t.Fatal(err)
	}
	row := projectedCredential{TenantID: id, Slug: "synthetic_projection", Version: credential.Version, Password: credential.Password}
	path := filepath.Join(t.TempDir(), "projection.json")
	save := func(value any) {
		t.Helper()
		raw, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	save([]projectedCredential{row})
	reader, err := NewProjectedCredentials(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.Get(ctx, id, row.Slug, row.Version)
	if err != nil || got.Password != credential.Password {
		t.Fatal("cannot read exact projection", err)
	}
	for _, bad := range []projectedCredential{{TenantID: uuid.New(), Slug: row.Slug, Version: row.Version}, {TenantID: id, Slug: "other_slug", Version: row.Version}, {TenantID: id, Slug: row.Slug, Version: "other-version"}} {
		if _, err = reader.Get(ctx, bad.TenantID, bad.Slug, bad.Version); !errors.Is(err, ErrCredentialMissing) {
			t.Fatal("projection binding bypass", err)
		}
	}
	if _, err = reader.Get(ctx, id, row.Slug, ""); !errors.Is(err, ErrInvalid) {
		t.Fatal("unpinned credential accepted")
	}
	if _, err = reader.Create(ctx, id, row.Slug); !errors.Is(err, ErrInvalid) {
		t.Fatal("runtime created credentials")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = reader.Get(canceled, id, row.Slug, row.Version); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
	for _, bad := range []any{nil, []projectedCredential{}, []projectedCredential{row, row}, []map[string]any{{"tenant_id": id, "slug": row.Slug, "version": row.Version, "password": row.Password, "extra": true}}} {
		save(bad)
		if _, err = NewProjectedCredentials(path); err == nil {
			t.Fatal("invalid projection accepted")
		}
	}
	save([]projectedCredential{row})
	if runtime.GOOS != "windows" {
		if err = os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err = NewProjectedCredentials(path); err == nil {
			t.Fatal("broad permissions accepted")
		}
		if err = os.Chmod(path, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.WriteFile(path, []byte("{partial"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = reader.Get(ctx, id, row.Slug, row.Version); !errors.Is(err, ErrUnavailable) {
		t.Fatal("corruption reported as absence")
	}
	if _, err = NewProjectedCredentials("relative.json"); !errors.Is(err, ErrInvalid) {
		t.Fatal("relative custody path accepted")
	}
}
