// Package pilotbootstrap prepares NEW operator-owned production PostgreSQL custody.
// It has no database/network client and never adopts, deletes or repairs a path.
package pilotbootstrap

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/backup"
	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)

var ErrUnavailable = errors.New("PostgreSQL preparation not confirmed; preserve original files and inspect before retrying")

type Descriptor struct {
	Namespace uuid.UUID       `json:"namespace"`
	Directory string          `json:"directory"`
	Backup    backup.Manifest `json:"encrypted_credentials"`
}
type credentials struct {
	Purpose   string            `json:"purpose"`
	Namespace uuid.UUID         `json:"namespace"`
	CreatedAt time.Time         `json:"created_at"`
	Passwords map[string]string `json:"passwords"`
}

// Prepare is Linux/root only; the sole added container capability is CHOWN.
// All passwords are random 256-bit values. Nothing sensitive is returned.
// Any error after mkdir may be an uncertain write: NEVER retry into another
// destination to replace potentially initialized custody without inspection.
func Prepare(ctx context.Context, directory, recipientFile, fingerprint string) (Descriptor, error) {
	fail := func() (Descriptor, error) { return Descriptor{}, ErrUnavailable }
	if runtime.GOOS != "linux" || os.Geteuid() != 0 || ctx.Err() != nil || !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || directory == "/" {
		return fail()
	}
	public, err := readPublic(recipientFile, fingerprint)
	if err != nil {
		return fail()
	}
	parent, leaf := filepath.Dir(directory), filepath.Base(directory)
	info, err := os.Lstat(parent)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || !owned(info, 0) {
		return fail()
	}
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil || resolved != parent {
		return fail()
	}
	anchor, err := os.OpenRoot(parent)
	if err != nil {
		return fail()
	}
	defer func() { _ = anchor.Close() }()
	opened, err := anchor.Stat(".")
	if err != nil || !os.SameFile(info, opened) || ctx.Err() != nil || anchor.Mkdir(leaf, 0700) != nil {
		return fail()
	}
	root, err := anchor.OpenRoot(leaf)
	if err != nil {
		return fail()
	}
	defer func() { _ = root.Close() }()
	namespace, err := uuid.NewRandom()
	if err != nil {
		return fail()
	}
	source := credentials{Purpose: "crmf-postgres-credentials-v1", Namespace: namespace, CreatedAt: time.Now().UTC(), Passwords: make(map[string]string)}
	defer func() {
		for k := range source.Passwords {
			delete(source.Passwords, k)
		}
	}()
	roles := []string{"postgres", "crmf_migrator", "crmf_core", "crmf_auth", "crmf_platform_reader", "crmf_platform_writer"}
	for _, role := range roles {
		var raw [32]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return fail()
		}
		source.Passwords[role] = base64.RawURLEncoding.EncodeToString(raw[:])
		clear(raw[:])
	}
	plain, err := json.Marshal(source)
	if err != nil {
		return fail()
	}
	defer clear(plain)
	// Preserve the original before publishing views. Short-lived Go strings are
	// not guaranteed zeroized; isolation/no core dumps remain operational controls.
	if publish(root, "credentials.json", plain, 0) != nil || root.Mkdir("backups", 0700) != nil {
		return fail()
	}
	store, err := backup.NewStore(filepath.Join(directory, "backups"), 1<<20)
	if err != nil {
		return fail()
	}
	manifest, err := store.Create(ctx, "postgres-credentials", string(public), func(ctx context.Context, w io.Writer) error {
		if ctx.Err() != nil {
			return ErrUnavailable
		}
		_, err := w.Write(plain)
		return err
	})
	if err != nil {
		return fail()
	}
	_, verified, err := store.Open(ctx, manifest.ID)
	if err != nil {
		return fail()
	}
	if verified.Close() != nil {
		return fail()
	}
	if ctx.Err() != nil {
		return fail()
	}
	sql := bootstrapSQL(namespace, source.Passwords)
	files := []struct {
		name string
		data string
		uid  int
	}{
		{"postgres-admin-password", source.Passwords["postgres"] + "\n", 999},
		{"postgres-init.sql", sql, 999},
		{"api.pgpass", pass("crmf_control", "crmf_core", source.Passwords) + pass("crmf_control", "crmf_auth", source.Passwords) + pass("crmf_analytics", "crmf_platform_reader", source.Passwords), 65532},
		{"operator.pgpass", pass("crmf_control", "crmf_migrator", source.Passwords) + pass("crmf_analytics", "crmf_migrator", source.Passwords), 65532},
		{"root-operator.pgpass", pass("crmf_control", "crmf_migrator", source.Passwords) + pass("crmf_analytics", "crmf_migrator", source.Passwords), 0},
		{"admin.pgpass", pass("crmf_control", "crmf_auth", source.Passwords), 65532},
	}
	for _, file := range files {
		data := []byte(file.data)
		err = publish(root, file.name, data, file.uid)
		clear(data)
		if err != nil || ctx.Err() != nil {
			return fail()
		}
	}
	if root.Mkdir("pgroot", 0700) != nil {
		return fail()
	}
	pgroot, err := root.OpenRoot("pgroot")
	if err != nil {
		return fail()
	}
	defer func() { _ = pgroot.Close() }()
	if publish(pgroot, ".crmf-prepared", []byte("crmf-pilot-postgres-v1:"+namespace.String()+"\n"), 999) != nil {
		return fail()
	}
	// Open while operator-owned; chmod before chown avoids needing FOWNER/DAC.
	fd, err := pgroot.Open(".")
	if err != nil {
		return fail()
	}
	if fd.Sync() != nil || fd.Chown(999, 999) != nil || fd.Sync() != nil {
		_ = fd.Close()
		return fail()
	}
	_ = fd.Close()
	descriptor := Descriptor{Namespace: namespace, Directory: directory, Backup: manifest}
	metadata, err := json.Marshal(descriptor)
	if err != nil || ctx.Err() != nil || publish(root, "prepared.json", metadata, 0) != nil || syncRoot(root) != nil || syncRoot(anchor) != nil {
		return fail()
	}
	return descriptor, nil
}

func publish(root *os.Root, name string, data []byte, uid int) error {
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0400)
	if err != nil {
		return ErrUnavailable
	}
	defer func() { _ = file.Close() }()
	if file.Chmod(0400) != nil {
		return ErrUnavailable
	}
	if _, err = file.Write(data); err != nil {
		return ErrUnavailable
	}
	if file.Sync() != nil || file.Chown(uid, uid) != nil || file.Sync() != nil || file.Close() != nil {
		return ErrUnavailable
	}
	return syncRoot(root)
}
func syncRoot(root *os.Root) error {
	fd, err := root.Open(".")
	if err != nil {
		return ErrUnavailable
	}
	defer func() { _ = fd.Close() }()
	return fd.Sync()
}
func readPublic(path, fingerprint string) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, ErrUnavailable
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return nil, ErrUnavailable
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(f, 8193))
	if err != nil || len(data) > 8192 {
		return nil, ErrUnavailable
	}
	key, _, options, rest, err := ssh.ParseAuthorizedKey(data)
	if err != nil || key.Type() != ssh.KeyAlgoED25519 || len(options) != 0 || len(strings.TrimSpace(string(rest))) != 0 || ssh.FingerprintSHA256(key) != fingerprint {
		return nil, ErrUnavailable
	}
	return data, nil
}
func pass(db, role string, passwords map[string]string) string {
	return "postgres:5432:" + db + ":" + role + ":" + passwords[role] + "\n"
}
func bootstrapSQL(namespace uuid.UUID, passwords map[string]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "-- crmf-pilot-bootstrap-v1:%s\n\\set ON_ERROR_STOP on\n", namespace)
	for _, role := range []string{"crmf_migrator", "crmf_core", "crmf_auth", "crmf_platform_reader", "crmf_platform_writer"} {
		capability := "NOCREATEROLE NOINHERIT"
		if role == "crmf_migrator" {
			capability = "CREATEROLE INHERIT"
		}
		fmt.Fprintf(&b, "CREATE ROLE %s LOGIN NOSUPERUSER NOCREATEDB NOREPLICATION NOBYPASSRLS %s PASSWORD '%s';\n", role, capability, passwords[role])
	}
	b.WriteString("CREATE DATABASE crmf_control OWNER crmf_migrator;\nCREATE DATABASE crmf_analytics OWNER crmf_migrator;\nREVOKE ALL ON DATABASE crmf_control, crmf_analytics FROM PUBLIC;\nGRANT CONNECT ON DATABASE crmf_control TO crmf_core, crmf_auth;\nGRANT CONNECT ON DATABASE crmf_analytics TO crmf_platform_reader, crmf_platform_writer;\n")
	for _, r := range []struct{ role, db, schema string }{{"crmf_core", "crmf_control", "core"}, {"crmf_auth", "crmf_control", "auth"}, {"crmf_platform_reader", "crmf_analytics", "platform"}, {"crmf_platform_writer", "crmf_analytics", "platform"}} {
		fmt.Fprintf(&b, "ALTER ROLE %s IN DATABASE %s SET search_path = %s, pg_catalog;\n", r.role, r.db, r.schema)
	}
	for _, db := range []string{"crmf_control", "crmf_analytics"} {
		fmt.Fprintf(&b, "\\connect %s\nREVOKE ALL ON SCHEMA public FROM PUBLIC;\nGRANT ALL ON SCHEMA public TO crmf_migrator;\n", db)
	}
	return b.String()
}
