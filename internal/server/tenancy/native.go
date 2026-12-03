package tenancy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/google/uuid"
)

// NativeFiles is privileged production custody, NOT an API runtime projection.
// Its directory and deployment namespace must be explicitly initialized once.
// It never adopts development files, replaces known credentials or rotates them.
type NativeFiles struct {
	directory string
	namespace uuid.UUID
	identity  os.FileInfo
}

// InitializeNativeCustody exclusively creates a NEW directory and namespace.
// The parent must already be private. Failure may leave state: inspect/recover,
// never delete/retry initialization to bypass a conflict.
func InitializeNativeCustody(ctx context.Context, directory string) (uuid.UUID, error) {
	if err := ctx.Err(); err != nil {
		return uuid.Nil, err
	}
	if runtime.GOOS != "linux" || !filepath.IsAbs(directory) {
		return uuid.Nil, ErrInvalid
	}
	parent := filepath.Dir(directory)
	if _, err := nativeDirectory(parent); err != nil {
		return uuid.Nil, err
	}
	namespace, err := uuid.NewRandom()
	if err != nil {
		return uuid.Nil, ErrUnavailable
	}
	if err = os.Mkdir(directory, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return uuid.Nil, ErrConflict
		}
		return uuid.Nil, ErrUnavailable
	}
	if err = publishNativeFile(directory, ".namespace", nativeMarker(namespace)); err != nil {
		return uuid.Nil, err
	}
	// Persist the newly created directory entry as well as its contents.
	if err = syncNativeDirectory(parent); err != nil {
		return uuid.Nil, err
	}
	return namespace, nil
}
func NewNativeFiles(directory string, namespace uuid.UUID) (*NativeFiles, error) {
	if runtime.GOOS != "linux" || !filepath.IsAbs(directory) || namespace == uuid.Nil {
		return nil, ErrInvalid
	}
	identity, err := nativeDirectory(directory)
	if err != nil {
		return nil, err
	}
	s := &NativeFiles{directory: directory, namespace: namespace, identity: identity}
	if err = s.check(); err != nil {
		return nil, err
	}
	return s, nil
}
func nativeMarker(id uuid.UUID) []byte { return []byte("crmf-tenant-custody-v1:" + id.String() + "\n") }
func nativeDirectory(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, ErrUnavailable
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != filepath.Clean(path) {
		return nil, ErrUnavailable
	}
	return info, nil
}
func (s *NativeFiles) check() error {
	info, err := nativeDirectory(s.directory)
	if err != nil || !os.SameFile(s.identity, info) {
		return ErrUnavailable
	}
	data, err := readNativeFile(filepath.Join(s.directory, ".namespace"))
	defer clear(data)
	if err != nil || !bytes.Equal(data, nativeMarker(s.namespace)) {
		return ErrUnavailable
	}
	return nil
}
func readNativeFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrCredentialMissing
	}
	if err != nil || !nativeRegular(info) {
		return nil, ErrUnavailable
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !nativeRegular(opened) {
		return nil, ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(f, 2049))
	if err != nil || len(data) > 2048 {
		clear(data)
		return nil, ErrUnavailable
	}
	return data, nil
}
func nativeRegular(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0 && info.Size() <= 2048
}
func syncNativeDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return ErrUnavailable
	}
	defer func() { _ = f.Close() }()
	if f.Sync() != nil {
		return ErrUnavailable
	}
	return nil
}
func publishNativeFile(directory, name string, data []byte) error {
	f, err := os.CreateTemp(directory, ".native-pending-*")
	if err != nil {
		return ErrUnavailable
	}
	temporary := f.Name()
	defer func() { _ = os.Remove(temporary) }()
	if err = f.Chmod(0400); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closed := f.Close()
	if err != nil || closed != nil {
		return ErrUnavailable
	}
	if err = os.Link(temporary, filepath.Join(directory, name)); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrConflict
		}
		return ErrUnavailable
	}
	// If this fails the final file may exist. Caller must recover by Get, not retry
	// creation with another password or remove the uncertain write.
	return syncNativeDirectory(directory)
}
func (s *NativeFiles) Get(ctx context.Context, id uuid.UUID, slug, version string) (Credential, error) {
	if err := ctx.Err(); err != nil {
		return Credential{}, err
	}
	if id == uuid.Nil || !ValidSlug(slug) || (version != "" && !versionPattern.MatchString(version)) {
		return Credential{}, ErrInvalid
	}
	if err := s.check(); err != nil {
		return Credential{}, err
	}
	data, err := readNativeFile(filepath.Join(s.directory, secretName(slug)+".json"))
	defer clear(data)
	if err != nil {
		return Credential{}, err
	}
	values, err := decodeNativeEnvelope(data)
	if err != nil {
		return Credential{}, err
	}
	parsed, err := uuid.Parse(values["version"])
	if err != nil || parsed == uuid.Nil || parsed.String() != values["version"] || values["purpose"] != "crmf-tenant-role-v1" || values["namespace"] != s.namespace.String() || values["tenant_id"] != id.String() || values["slug"] != slug || (version != "" && version != values["version"]) {
		return Credential{}, ErrUnavailable
	}
	result := Credential{TenantID: id, Version: values["version"], Password: values["password"]}
	if !validCredential(result, id) {
		return Credential{}, ErrUnavailable
	}
	if err = ctx.Err(); err != nil {
		return Credential{}, err
	}
	return result, nil
}
func (s *NativeFiles) Create(ctx context.Context, id uuid.UUID, slug string) (Credential, error) {
	if err := ctx.Err(); err != nil {
		return Credential{}, err
	}
	if id == uuid.Nil || !ValidSlug(slug) {
		return Credential{}, ErrInvalid
	}
	if err := s.check(); err != nil {
		return Credential{}, err
	}
	value, err := newCredential(id)
	if err != nil {
		return Credential{}, err
	}
	data, err := json.Marshal(map[string]string{"purpose": "crmf-tenant-role-v1", "namespace": s.namespace.String(), "tenant_id": id.String(), "slug": slug, "version": value.Version, "password": value.Password})
	if err != nil {
		return Credential{}, ErrUnavailable
	}
	defer clear(data)
	if err = ctx.Err(); err != nil {
		return Credential{}, err
	}
	if err = publishNativeFile(s.directory, secretName(slug)+".json", data); err != nil {
		return Credential{}, err
	}
	return value, nil
}
func decodeNativeEnvelope(data []byte) (map[string]string, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, ErrUnavailable
	}
	values := map[string]string{}
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return nil, ErrUnavailable
		}
		name, ok := token.(string)
		if !ok {
			return nil, ErrUnavailable
		}
		if _, duplicate := values[name]; duplicate {
			return nil, ErrUnavailable
		}
		switch name {
		case "purpose", "namespace", "tenant_id", "slug", "version", "password":
		default:
			return nil, ErrUnavailable
		}
		var value string
		if d.Decode(&value) != nil {
			return nil, ErrUnavailable
		}
		values[name] = value
	}
	token, err = d.Token()
	if err != nil || token != json.Delim('}') {
		return nil, ErrUnavailable
	}
	var extra any
	if !errors.Is(d.Decode(&extra), io.EOF) || len(values) != 6 {
		return nil, ErrUnavailable
	}
	return values, nil
}
