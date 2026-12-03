// Package backup captures encrypted artifacts for privileged operator processes.
// It is not an HTTP download handler and never handles decryption identities.
package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)

var ErrUnavailable = errors.New("backup operation unavailable; inspect existing artifacts before retry")

type Manifest struct {
	Version   int       `json:"version"`
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"created_at"`
	Recipient string    `json:"recipient"`
	Bytes     int64     `json:"bytes"`
	SHA256    string    `json:"sha256"`
}
type Producer func(context.Context, io.Writer) error
type Store struct {
	directory string
	limit     int64
	identity  os.FileInfo
}

const ProbePayload = "CRMF recovery probe v1\nSynthetic only; no production data or secrets.\n"

func NewStore(directory string, limit int64) (*Store, error) {
	if !filepath.IsAbs(directory) || limit < 1024 || limit > 10<<30 {
		return nil, ErrUnavailable
	}
	info, err := checkDirectory(directory)
	if err != nil {
		return nil, err
	}
	return &Store{directory, limit, info}, nil
}
func checkDirectory(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return nil, ErrUnavailable
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || (runtime.GOOS != "windows" && resolved != filepath.Clean(path)) || (runtime.GOOS == "windows" && !strings.EqualFold(resolved, filepath.Clean(path))) {
		return nil, ErrUnavailable
	}
	return info, nil
}
func (s *Store) check() error {
	info, err := checkDirectory(s.directory)
	if err != nil || !os.SameFile(info, s.identity) {
		return ErrUnavailable
	}
	return nil
}
func recipient(value string) (age.Recipient, string, error) {
	if len(value) > 8192 {
		return nil, "", ErrUnavailable
	}
	pub, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(value))
	if err != nil || pub.Type() != ssh.KeyAlgoED25519 || len(options) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return nil, "", ErrUnavailable
	}
	r, err := agessh.NewEd25519Recipient(pub)
	if err != nil {
		return nil, "", ErrUnavailable
	}
	return r, ssh.FingerprintSHA256(pub), nil
}
func validKind(kind string) bool {
	return kind == "control" || kind == "analytics" || kind == "recovery-probe" || kind == "postgres-credentials" || kind == "device-signing-key"
}

// Create publishes a manifest ONLY after the producer succeeds, the age stream
// closes, ciphertext is fsynced and linked without replacement. Failure before
// the manifest is committed cannot appear as a completed backup. A late fsync
// failure is an uncertain write: retain/inspect, never overwrite it automatically.
func (s *Store) Create(ctx context.Context, kind, public string, produce Producer) (Manifest, error) {
	var zero Manifest
	if ctx.Err() != nil || !validKind(kind) || produce == nil || s.check() != nil {
		return zero, ErrUnavailable
	}
	r, fingerprint, err := recipient(public)
	if err != nil {
		return zero, err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return zero, ErrUnavailable
	}
	f, err := os.CreateTemp(s.directory, ".backup-pending-*")
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()
	if f.Chmod(0400) != nil {
		return zero, ErrUnavailable
	}
	output := &boundedCipher{w: f, h: sha256.New(), remaining: s.limit}
	encrypted, err := age.Encrypt(output, r)
	if err != nil {
		return zero, ErrUnavailable
	}
	input := &countInput{ctx: ctx, w: encrypted}
	if err = produce(ctx, input); err != nil || input.n == 0 || ((kind == "control" || kind == "analytics") && string(input.prefix) != "PGDMP") {
		return zero, ErrUnavailable
	}
	if ctx.Err() != nil || encrypted.Close() != nil || f.Sync() != nil {
		return zero, ErrUnavailable
	}
	manifest := Manifest{Version: 1, ID: id, Kind: kind, CreatedAt: time.Now().UTC(), Recipient: fingerprint, Bytes: output.n, SHA256: hex.EncodeToString(output.h.Sum(nil))}
	if f.Close() != nil || os.Link(f.Name(), filepath.Join(s.directory, id.String()+".age")) != nil {
		return zero, ErrUnavailable
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return zero, ErrUnavailable
	}
	metadata, err := os.CreateTemp(s.directory, ".backup-manifest-*")
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = metadata.Close(); _ = os.Remove(metadata.Name()) }()
	if metadata.Chmod(0400) != nil {
		return zero, ErrUnavailable
	}
	if _, err = metadata.Write(data); err != nil {
		return zero, ErrUnavailable
	}
	if metadata.Sync() != nil || metadata.Close() != nil {
		return zero, ErrUnavailable
	}
	if ctx.Err() != nil || os.Link(metadata.Name(), filepath.Join(s.directory, id.String()+".json")) != nil {
		return zero, ErrUnavailable
	}
	directory, err := os.Open(s.directory)
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = directory.Close() }()
	if directory.Sync() != nil && runtime.GOOS != "windows" {
		return zero, ErrUnavailable
	}
	return manifest, nil
}

type boundedCipher struct {
	w            io.Writer
	h            hash.Hash
	remaining, n int64
}

func (w *boundedCipher) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, ErrUnavailable
	}
	n, err := w.w.Write(p)
	_, _ = w.h.Write(p[:n])
	w.remaining -= int64(n)
	w.n += int64(n)
	return n, err
}

type countInput struct {
	ctx    context.Context
	w      io.Writer
	n      int64
	prefix []byte
}

func (w *countInput) Write(p []byte) (int, error) {
	if w.ctx.Err() != nil {
		return 0, ErrUnavailable
	}
	if len(w.prefix) < 5 {
		take := min(5-len(w.prefix), len(p))
		w.prefix = append(w.prefix, p[:take]...)
	}
	n, err := w.w.Write(p)
	w.n += int64(n)
	return n, err
}

// Open verifies a committed manifest and the complete ciphertext, then returns
// the SAME verified descriptor rewound. It does not prove decryption/restoration
// or cross-database/custody consistency. Caller must authorize before invoking.
func (s *Store) Open(ctx context.Context, id uuid.UUID) (Manifest, *os.File, error) {
	fail := func() (Manifest, *os.File, error) { return Manifest{}, nil, ErrUnavailable }
	if id == uuid.Nil || ctx.Err() != nil || s.check() != nil {
		return fail()
	}
	meta, err := privateOpen(filepath.Join(s.directory, id.String()+".json"), 4096)
	if err != nil {
		return fail()
	}
	data, err := io.ReadAll(io.LimitReader(meta, 4097))
	_ = meta.Close()
	if err != nil || len(data) > 4096 {
		return fail()
	}
	var m Manifest
	if json.Unmarshal(data, &m) != nil {
		return fail()
	}
	canonical, err := json.Marshal(m)
	if err != nil || !bytes.Equal(canonical, data) || m.Version != 1 || m.ID != id || !validKind(m.Kind) || m.Bytes <= 0 || m.Bytes > s.limit || len(m.SHA256) != 64 || strings.Trim(m.SHA256, "0123456789abcdef") != "" || !strings.HasPrefix(m.Recipient, "SHA256:") {
		return fail()
	}
	f, err := privateOpen(filepath.Join(s.directory, id.String()+".age"), s.limit)
	if err != nil {
		return fail()
	}
	h := sha256.New()
	n, err := io.Copy(h, &contextReader{ctx: ctx, r: io.LimitReader(f, s.limit+1)})
	if err != nil || n != m.Bytes || fmt.Sprintf("%x", h.Sum(nil)) != m.SHA256 {
		_ = f.Close()
		return fail()
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return fail()
	}
	return m, f, nil
}
func privateOpen(path string, limit int64) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return nil, ErrUnavailable
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() || (runtime.GOOS != "windows" && opened.Mode().Perm()&0077 != 0) {
		_ = f.Close()
		return nil, ErrUnavailable
	}
	return f, nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
