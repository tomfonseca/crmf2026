//go:build integration && linux

package devicesigning_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"github.com/crmf/crmf/internal/backup"
	"github.com/crmf/crmf/internal/devicesigning"
	"github.com/crmf/crmf/internal/server/config"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/server/migrate"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/ssh"
)

const base = "/tmp/crmf-key-custody"

func fixture(t *testing.T, role string) (context.Context, *pgxpool.Pool, string) {
	t.Helper()
	if os.Getenv("CRMF_DEVICE_KEY_TEST") != "1" || os.Getenv("PGHOST") != "/tmp/crmf-key-fixture/socket" {
		t.Skip("requires disposable device signing fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	dsn := "host=/tmp/crmf-key-fixture/socket port=55432 dbname=crmf_control user=" + role + " sslmode=disable"
	p, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(p.Close)
	var marker string
	if p.QueryRow(ctx, "SELECT current_setting('cluster_name')").Scan(&marker) != nil || marker != "crmf-device-key-fixture" {
		t.Fatal("not owned fixture")
	}
	return ctx, p, dsn
}
func TestOperatorCustody(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("root operator stage only")
	}
	ctx, admin, dsn := fixture(t, "crmf_migrator")
	if e := migrate.Up(ctx, dsn, "control"); e != nil {
		t.Fatal(e)
	}
	if os.Mkdir(base, 0700) != nil {
		t.Fatal("new fixture custody required")
	}
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	defer clear(priv)
	public, e := ssh.NewPublicKey(pub)
	if e != nil {
		t.Fatal(e)
	}
	recipient := base + "/recipient.pub"
	if os.WriteFile(recipient, ssh.MarshalAuthorizedKey(public), 0400) != nil {
		t.Fatal("recipient")
	}
	fingerprint := ssh.FingerprintSHA256(public)
	init := func(path string) (devicesigning.Descriptor, error) {
		return devicesigning.Initialize(ctx, dsn, path, recipient, fingerprint)
	}
	// Synthetic pre-existing human custody must neither prevent independent
	// device initialization nor be adopted or changed by it.
	if _, e = admin.Exec(ctx, "INSERT INTO auth.production_key_custody(key_version,key_sha256)VALUES($1,$2)", uuid.New(), strings.Repeat("a", 64)); e != nil {
		t.Fatal(e)
	}
	if _, e = admin.Exec(ctx, "INSERT INTO core.device_attempts VALUES('pair','global',0,statement_timestamp(),1)"); e != nil {
		t.Fatal(e)
	}
	if _, e = init(base + "/occupied"); e == nil {
		t.Fatal("adopted existing device state")
	}
	if _, e = os.Stat(base + "/occupied"); !os.IsNotExist(e) {
		t.Fatal("published before device-state guard")
	}
	// Cleanup only disposable synthetic rate fixture; not a reset of real custody.
	if _, e = admin.Exec(ctx, "TRUNCATE core.device_attempts"); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	success := make(chan devicesigning.Descriptor, 4)
	for i := range 4 {
		wg.Go(func() {
			d, e := init(filepath.Join(base, "master-"+string(rune('a'+i))))
			if e == nil {
				success <- d
			}
		})
	}
	wg.Wait()
	close(success)
	var descriptor devicesigning.Descriptor
	count := 0
	for d := range success {
		descriptor = d
		count++
	}
	if count != 1 {
		t.Fatal("initialization must have one winner")
	}
	if _, e = devicesigning.Initialize(ctx, dsn, base+"/wrong-recipient", recipient, "SHA256:wrong"); e == nil {
		t.Fatal("unpinned recipient accepted")
	}
	if descriptor.EncryptedCopy == nil || descriptor.EncryptedCopy.Kind != "device-signing-key" {
		t.Fatal("missing committed encrypted preservation")
	}
	original, e := os.ReadFile(descriptor.KeyFile)
	if e != nil {
		t.Fatal("master missing")
	}
	defer clear(original)
	identity, e := agessh.NewEd25519Identity(priv)
	if e != nil {
		t.Fatal(e)
	}
	store, e := backup.NewStore(filepath.Join(filepath.Dir(descriptor.KeyFile), "encrypted"), 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	_, cipher, e := store.Open(ctx, descriptor.EncryptedCopy.ID)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = cipher.Close() }()
	reader, e := age.Decrypt(cipher, identity)
	if e != nil {
		t.Fatal("synthetic decrypt failed")
	}
	plain, e := io.ReadAll(io.LimitReader(reader, 1025))
	defer clear(plain)
	if e != nil || !bytes.Equal(plain, original) {
		t.Fatal("encrypted preservation differs")
	}
	var humanPin string
	if admin.QueryRow(ctx, "SELECT key_sha256 FROM auth.production_key_custody").Scan(&humanPin) != nil || humanPin != strings.Repeat("a", 64) {
		t.Fatal("changed human custody")
	}
	// Runtime roles cannot initialize, insert, mutate, delete or truncate pins.
	_, core, _ := fixture(t, "crmf_core")
	for _, sql := range []string{"SELECT core.initialize_device_signing(gen_random_uuid(),decode(repeat('00',32),'hex'))", "INSERT INTO core.device_signing_custody(key_version,public_key)VALUES(gen_random_uuid(),decode(repeat('00',32),'hex'))", "UPDATE core.device_signing_custody SET key_version=gen_random_uuid()", "DELETE FROM core.device_signing_custody", "TRUNCATE core.device_signing_custody"} {
		if _, e = core.Exec(ctx, sql); e == nil {
			t.Fatal("runtime changed custody")
		}
	}
	for _, sql := range []string{"UPDATE core.device_signing_custody SET key_version=gen_random_uuid()", "DELETE FROM core.device_signing_custody", "TRUNCATE core.device_signing_custody"} {
		if _, e = admin.Exec(ctx, sql); e == nil {
			t.Fatal("terminal pin changed")
		}
	}
	if _, e = init(base + "/replacement"); e == nil {
		t.Fatal("reinitialized existing custody")
	}
	project := func(source, dest string) (devicesigning.Descriptor, error) {
		return devicesigning.Project(ctx, dsn, source, dest)
	}
	link := base + "/alias"
	if os.Link(descriptor.KeyFile, link) != nil {
		t.Fatal("hardlink fixture")
	}
	if _, e = project(link, base+"/bad-hardlink"); e == nil {
		t.Fatal("hardlink source adopted")
	}
	if os.Remove(link) != nil {
		t.Fatal("hardlink fixture cleanup")
	}
	if os.Symlink(descriptor.KeyFile, link) != nil {
		t.Fatal("symlink fixture")
	}
	if _, e = project(link, base+"/bad-symlink"); e == nil {
		t.Fatal("symlink source adopted")
	}
	wrong := base + "/wrong-purpose.json"
	if os.WriteFile(wrong, bytes.Replace(original, []byte(devicesigning.Purpose), []byte("crmf-auth-mfa-v1"), 1), 0400) != nil {
		t.Fatal("purpose fixture")
	}
	if _, e = project(wrong, base+"/bad-purpose"); e == nil {
		t.Fatal("wrong purpose adopted")
	}
	projected, e := project(descriptor.KeyFile, base+"/runtime")
	if e != nil {
		t.Fatal("projection failed")
	}
	if _, e = project(descriptor.KeyFile, base+"/runtime"); e == nil {
		t.Fatal("overwrote existing projection")
	}
	if os.WriteFile(base+"/runtime/root-owned.json", original, 0400) != nil {
		t.Fatal("wrong-owner fixture")
	}
	// A failed audit after file publication is uncertain: retain the projection,
	// roll back the audit, and refuse replacement instead of retrying the write.
	if _, e = admin.Exec(ctx, "REVOKE INSERT ON core.audit_log FROM crmf_migrator"); e != nil {
		t.Fatal(e)
	}
	if _, e = project(descriptor.KeyFile, base+"/uncertain"); e == nil {
		t.Fatal("projection audit failure hidden")
	}
	if _, e = admin.Exec(ctx, "GRANT INSERT ON core.audit_log TO crmf_migrator"); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Lstat(base + "/uncertain/" + devicesigning.Filename); e != nil {
		t.Fatal("uncertain artifact was deleted")
	}
	if _, e = project(descriptor.KeyFile, base+"/uncertain"); e == nil {
		t.Fatal("uncertain artifact overwritten")
	}
	after, e := os.ReadFile(descriptor.KeyFile)
	if e != nil || !bytes.Equal(after, original) {
		t.Fatal("master changed")
	}
	clear(after)
	// Test-only traversal to emulate a selected file bind under /run/secrets.
	// Master/encrypted directories stay root-private; no real custody is changed.
	if os.Chmod(base+"/runtime", 0755) != nil || os.Chmod(base, 0711) != nil {
		t.Fatal("fixture traversal")
	}
	data, e := json.Marshal(projected)
	if e != nil || os.WriteFile("/tmp/crmf-key-public.json", data, 0444) != nil {
		t.Fatal("public descriptor")
	}
	var audits int
	if admin.QueryRow(ctx, "SELECT count(*) FROM core.audit_log WHERE action IN('device_signing.initialized','device_signing.projected')").Scan(&audits) != nil || audits != 2 {
		t.Fatal("custody audits not atomic")
	}
}
func TestPinnedRuntime(t *testing.T) {
	if os.Geteuid() != 65532 {
		t.Skip("runtime identity stage only")
	}
	ctx, core, _ := fixture(t, "crmf_core")
	data, e := os.ReadFile("/tmp/crmf-key-public.json")
	if e != nil {
		t.Fatal("operator stage missing")
	}
	var d devicesigning.Descriptor
	if json.Unmarshal(data, &d) != nil {
		t.Fatal("descriptor")
	}
	cfg := config.DeviceSigning{ProjectionFile: d.KeyFile, Version: d.Version, PublicSHA256: d.PublicSHA256}
	signer, e := deviceauth.NewPinnedSigner(ctx, core, cfg)
	if e != nil || signer == nil {
		t.Fatal("coherent runtime pin rejected")
	}
	key, e := devicesigning.LoadRuntime(ctx, core, cfg)
	if e != nil || len(key) != ed25519.PrivateKeySize {
		t.Fatal("material rejected")
	}
	defer clear(key)
	var pinnedPublic []byte
	if core.QueryRow(ctx, "SELECT public_key FROM core.device_signing_custody").Scan(&pinnedPublic) != nil || !ed25519.Verify(pinnedPublic, []byte("synthetic pin check"), ed25519.Sign(key, []byte("synthetic pin check"))) {
		t.Fatal("loaded signer does not prove pinned public identity")
	}
	// Explicit synthetic ACL fault, limited to this disposable cluster.
	_, privileged, _ := fixture(t, "postgres")
	if _, e = privileged.Exec(ctx, "GRANT crmf_migrator TO crmf_core"); e != nil {
		t.Fatal(e)
	}
	if _, e = devicesigning.LoadRuntime(ctx, core, cfg); e == nil {
		t.Fatal("runtime role membership escalation accepted")
	}
	if _, e = privileged.Exec(ctx, "REVOKE crmf_migrator FROM crmf_core"); e != nil {
		t.Fatal(e)
	}
	if _, e = deviceauth.NewPinnedSigner(ctx, core, cfg); e != nil {
		t.Fatal("restored restricted runtime rejected")
	}
	_, admin, _ := fixture(t, "crmf_migrator")
	if _, e = devicesigning.LoadRuntime(ctx, admin, cfg); e == nil {
		t.Fatal("migrator used as runtime")
	}
	_, auth, _ := fixture(t, "crmf_auth")
	if _, e = devicesigning.LoadRuntime(ctx, auth, cfg); e == nil {
		t.Fatal("human role used as runtime")
	}
	for _, bad := range []config.DeviceSigning{{ProjectionFile: d.KeyFile, Version: uuid.NewString(), PublicSHA256: d.PublicSHA256}, {ProjectionFile: d.KeyFile, Version: d.Version, PublicSHA256: strings.Repeat("0", 64)}, {ProjectionFile: base + "/runtime/root-owned.json", Version: d.Version, PublicSHA256: d.PublicSHA256}} {
		if _, e = devicesigning.LoadRuntime(ctx, core, bad); e == nil {
			t.Fatal("alien configuration accepted")
		}
	}
	raw, e := os.ReadFile(d.KeyFile)
	if e != nil {
		t.Fatal("projection missing")
	}
	defer clear(raw)
	dir := t.TempDir()
	path := filepath.Join(dir, "key.json")
	cfg.ProjectionFile = path
	var alien map[string]string
	if json.Unmarshal(raw, &alien) != nil {
		t.Fatal("seed fixture")
	}
	alien["seed"] = base64.StdEncoding.EncodeToString(make([]byte, 32))
	alienBytes, e := json.Marshal(alien)
	if e != nil {
		t.Fatal("seed fixture")
	}
	defer clear(alienBytes)
	cases := [][]byte{alienBytes, bytes.Replace(raw, []byte(devicesigning.Purpose), []byte("crmf-auth-mfa-v1"), 1), append(append([]byte{}, raw...), []byte(" {}")...), bytes.Replace(raw, []byte(`"purpose":`), []byte(`"unknown":`), 1), append([]byte(`{"purpose":"duplicate",`), raw[1:]...), []byte(`null`), bytes.Repeat([]byte("x"), 1025), bytes.Replace(raw, []byte(d.Version), []byte(uuid.NewString()), 1), bytes.Replace(raw, []byte(`"seed":`), []byte(`"key":`), 1)}
	for _, body := range cases {
		if os.WriteFile(path, body, 0400) != nil {
			t.Fatal("invalid fixture")
		}
		if _, e = devicesigning.LoadRuntime(ctx, core, cfg); e == nil {
			t.Fatal("malformed envelope accepted")
		}
		if os.Remove(path) != nil {
			t.Fatal("fixture cleanup")
		}
	}
	if os.WriteFile(path, raw, 0600) != nil {
		t.Fatal("mode fixture")
	}
	if _, e = devicesigning.LoadRuntime(ctx, core, cfg); e == nil {
		t.Fatal("writable material accepted")
	}
	if os.Chmod(path, 0400) != nil {
		t.Fatal("mode fixture")
	}
	if _, e = devicesigning.LoadRuntime(ctx, core, cfg); e != nil {
		t.Fatal("valid private copy rejected")
	}
	alias := filepath.Join(dir, "alias")
	if os.Link(path, alias) != nil {
		t.Fatal("link fixture")
	}
	if _, e = devicesigning.LoadRuntime(ctx, core, cfg); e == nil {
		t.Fatal("hardlinked material accepted")
	}
	if os.Remove(alias) != nil {
		t.Fatal("link cleanup")
	}
	if os.Symlink(path, alias) != nil {
		t.Fatal("symlink fixture")
	}
	cfg.ProjectionFile = alias
	if _, e = devicesigning.LoadRuntime(ctx, core, cfg); e == nil {
		t.Fatal("symlink material accepted")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = devicesigning.LoadRuntime(cancelled, core, cfg); e == nil {
		t.Fatal("cancelled load accepted")
	}
}
