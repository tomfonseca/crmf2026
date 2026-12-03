package devicesigning

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/crmf/crmf/internal/backup"
	"github.com/crmf/crmf/internal/privateprojection"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/ssh"
)

type Descriptor struct {
	Version       string           `json:"version"`
	PublicSHA256  string           `json:"public_sha256"`
	KeyFile       string           `json:"key_file"`
	EncryptedCopy *backup.Manifest `json:"encrypted_copy,omitempty"`
}

func operator(ctx context.Context, connection string) (*pgx.Conn, pgx.Tx, error) {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 || os.Getegid() != 0 || ctx.Err() != nil {
		return nil, nil, ErrUnavailable
	}
	conn, e := pgx.Connect(ctx, connection)
	if e != nil {
		return nil, nil, ErrUnavailable
	}
	var ok bool
	if conn.QueryRow(ctx, "SELECT current_user='crmf_migrator' AND NOT(rolsuper OR rolbypassrls) FROM pg_roles WHERE rolname=current_user").Scan(&ok) != nil || !ok {
		_ = conn.Close(ctx)
		return nil, nil, ErrUnavailable
	}
	tx, e := conn.Begin(ctx)
	if e != nil {
		_ = conn.Close(ctx)
		return nil, nil, ErrUnavailable
	}
	if _, e = tx.Exec(ctx, "SET LOCAL statement_timeout='20s'; SET LOCAL lock_timeout='1s'"); e != nil {
		closeOperator(conn, tx)
		return nil, nil, ErrUnavailable
	}
	return conn, tx, nil
}
func closeOperator(conn *pgx.Conn, tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = tx.Rollback(ctx)
	_ = conn.Close(ctx)
}
func newDirectory(ctx context.Context, path string) (*os.Root, *os.Root, error) {
	if ctx.Err() != nil || !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
		return nil, nil, ErrUnavailable
	}
	parent := filepath.Dir(path)
	info, e := os.Lstat(parent)
	if e != nil || !privateDirectory(info) {
		return nil, nil, ErrUnavailable
	}
	resolved, e := filepath.EvalSymlinks(parent)
	if e != nil || resolved != parent {
		return nil, nil, ErrUnavailable
	}
	anchor, e := os.OpenRoot(parent)
	if e != nil {
		return nil, nil, ErrUnavailable
	}
	opened, e := anchor.Stat(".")
	if e != nil || !os.SameFile(info, opened) || anchor.Mkdir(filepath.Base(path), 0700) != nil {
		_ = anchor.Close()
		return nil, nil, ErrUnavailable
	}
	root, e := anchor.OpenRoot(filepath.Base(path))
	if e != nil {
		_ = anchor.Close()
		return nil, nil, ErrUnavailable
	}
	return anchor, root, nil
}
func syncRoot(r *os.Root) error {
	f, e := r.Open(".")
	if e != nil {
		return ErrUnavailable
	}
	defer func() { _ = f.Close() }()
	return f.Sync()
}
func publicRecipient(path, fingerprint string) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, ErrUnavailable
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return nil, ErrUnavailable
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, ErrUnavailable
	}
	defer func() { _ = f.Close() }()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(info, opened) {
		return nil, ErrUnavailable
	}
	data, e := io.ReadAll(io.LimitReader(f, 8193))
	if e != nil || len(data) > 8192 {
		return nil, ErrUnavailable
	}
	pub, _, options, rest, e := ssh.ParseAuthorizedKey(data)
	if e != nil || pub.Type() != ssh.KeyAlgoED25519 || len(options) != 0 || len(bytes.TrimSpace(rest)) != 0 || ssh.FingerprintSHA256(pub) != fingerprint {
		return nil, ErrUnavailable
	}
	return data, nil
}

// Initialize creates only NEW device signing custody in a fresh device plane.
// Completed encrypted preservation precedes master publication and DB commit.
// Any failure is uncertain: retain all artifacts; never retry into another path.
func Initialize(ctx context.Context, connection, directory, recipientFile, fingerprint string) (Descriptor, error) {
	zero := Descriptor{}
	if runtime.GOOS != "linux" || os.Geteuid() != 0 || os.Getegid() != 0 || ctx.Err() != nil {
		return zero, ErrUnavailable
	}
	public, e := publicRecipient(recipientFile, fingerprint)
	if e != nil {
		return zero, ErrUnavailable
	}
	conn, tx, e := operator(ctx, connection)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer closeOperator(conn, tx)
	seed := make([]byte, 32)
	defer clear(seed)
	if _, e = rand.Read(seed); e != nil {
		return zero, ErrUnavailable
	}
	key := ed25519.NewKeyFromSeed(seed)
	defer clear(key)
	version, e := uuid.NewRandom()
	if e != nil {
		return zero, ErrUnavailable
	}
	pub := key.Public().(ed25519.PublicKey)
	if control.New(tx).InitializeDeviceSigning(ctx, control.InitializeDeviceSigningParams{KeyVersion: pgtype.UUID{Bytes: version, Valid: true}, PublicKey: pub}) != nil {
		return zero, ErrUnavailable
	}
	anchor, root, e := newDirectory(ctx, directory)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = root.Close(); _ = anchor.Close() }()
	data, e := envelope(seed, version.String())
	if e != nil || root.Mkdir("encrypted", 0700) != nil {
		return zero, ErrUnavailable
	}
	defer clear(data)
	store, e := backup.NewStore(filepath.Join(directory, "encrypted"), 1<<20)
	if e != nil {
		return zero, ErrUnavailable
	}
	manifest, e := store.Create(ctx, "device-signing-key", string(public), func(ctx context.Context, w io.Writer) error {
		if ctx.Err() != nil {
			return ErrUnavailable
		}
		_, err := w.Write(data)
		return err
	})
	if e != nil {
		return zero, ErrUnavailable
	}
	_, verified, e := store.Open(ctx, manifest.ID)
	if e != nil {
		return zero, ErrUnavailable
	}
	if verified.Close() != nil {
		return zero, ErrUnavailable
	}
	file, e := root.OpenFile(Filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0400)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = file.Close() }()
	if file.Chmod(0400) != nil {
		return zero, ErrUnavailable
	}
	if _, e = file.Write(data); e != nil {
		return zero, ErrUnavailable
	}
	if file.Sync() != nil || file.Close() != nil || syncRoot(root) != nil || syncRoot(anchor) != nil || ctx.Err() != nil || tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return Descriptor{Version: version.String(), PublicSHA256: digest(pub), KeyFile: filepath.Join(directory, Filename), EncryptedCopy: &manifest}, nil
}

// Project reads only the original pinned purpose envelope. No key generation,
// global custody mount, rotation, adoption, repair or environment fallback.
func Project(ctx context.Context, connection, source, directory string) (Descriptor, error) {
	zero := Descriptor{}
	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || directory == "/" {
		return zero, ErrUnavailable
	}
	conn, tx, e := operator(ctx, connection)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer closeOperator(conn, tx)
	pin, e := control.New(tx).DeviceSigningPin(ctx)
	if e != nil || !pin.KeyVersion.Valid || len(pin.PublicKey) != 32 {
		return zero, ErrUnavailable
	}
	descriptor := Descriptor{Version: uuid.UUID(pin.KeyVersion.Bytes).String(), PublicSHA256: digest(pin.PublicKey), KeyFile: filepath.Join(directory, Filename)}
	key, e := readMaterial(ctx, source, 0, descriptor.Version, descriptor.PublicSHA256)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer clear(key)
	seed := key.Seed()
	defer clear(seed)
	data, e := envelope(seed, descriptor.Version)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer clear(data)
	if privateprojection.Publish(ctx, directory, Filename, data) != nil || control.New(tx).AuditDeviceSigningProjection(ctx, pgtype.Text{String: descriptor.Version, Valid: true}) != nil || ctx.Err() != nil || tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return descriptor, nil
}
