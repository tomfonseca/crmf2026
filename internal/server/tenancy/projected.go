package tenancy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/google/uuid"
)

// ProjectedCredentials reads only the explicitly projected runtime credentials,
// never the provisioner's custody directory. It cannot create/rotate a secret.
// Deploy mounts this private, version-pinned projection read-only per process.
type ProjectedCredentials struct{ path string }
type projectedCredential struct {
	TenantID uuid.UUID `json:"tenant_id"`
	Slug     string    `json:"slug"`
	Version  string    `json:"version"`
	Password string    `json:"password"`
}

func NewProjectedCredentials(path string) (*ProjectedCredentials, error) {
	if !filepath.IsAbs(path) {
		return nil, ErrInvalid
	}
	p := &ProjectedCredentials{path: path}
	if _, err := p.read(); err != nil {
		return nil, err
	}
	return p, nil
}
func (p *ProjectedCredentials) read() ([]projectedCredential, error) {
	info, err := os.Lstat(p.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return nil, ErrUnavailable
	}
	f, err := os.Open(p.path)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, ErrUnavailable
	}
	decoder := json.NewDecoder(io.LimitReader(f, 65537))
	decoder.DisallowUnknownFields()
	var rows []projectedCredential
	if decoder.Decode(&rows) != nil || len(rows) == 0 || len(rows) > 100 {
		return nil, ErrUnavailable
	}
	var extra any
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return nil, ErrUnavailable
	}
	ids := map[uuid.UUID]bool{}
	slugs := map[string]bool{}
	for _, r := range rows {
		if ids[r.TenantID] || slugs[r.Slug] || !slugPattern.MatchString(r.Slug) || !validCredential(Credential{TenantID: r.TenantID, Version: r.Version, Password: r.Password}, r.TenantID) {
			return nil, ErrUnavailable
		}
		ids[r.TenantID] = true
		slugs[r.Slug] = true
	}
	return rows, nil
}
func (p *ProjectedCredentials) Get(ctx context.Context, id uuid.UUID, slug, version string) (Credential, error) {
	if ctx.Err() != nil {
		return Credential{}, ctx.Err()
	}
	if id == uuid.Nil || !slugPattern.MatchString(slug) || !versionPattern.MatchString(version) {
		return Credential{}, ErrInvalid
	}
	rows, err := p.read()
	if err != nil {
		return Credential{}, err
	}
	for _, r := range rows {
		if r.TenantID == id && r.Slug == slug && r.Version == version {
			return Credential{TenantID: id, Version: r.Version, Password: r.Password}, nil
		}
	}
	return Credential{}, ErrCredentialMissing
}
func (*ProjectedCredentials) Create(context.Context, uuid.UUID, string) (Credential, error) {
	return Credential{}, ErrInvalid
}
