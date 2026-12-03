package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"debug/pe"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/release"
)

func stagingFixture(t *testing.T) (*Stager, ed25519.PrivateKey) {
	t.Helper()
	public, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	base := t.TempDir()
	s, e := CreateStager(context.Background(), filepath.Join(base, "metadata"), filepath.Join(base, "versions"), strings.Repeat("b", 64), public, "amd64")
	if e != nil {
		t.Fatal(e)
	}
	// ONLY external Windows certificate policy is substituted. Ed25519, hash,
	// actual PE parser, native files/ACLs/lease and SQLite are not substituted.
	s.authenticode = func(string) error { return nil }
	t.Cleanup(func() {
		clear(key)
		if !s.closed {
			if err := s.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	return s, key
}
func minimalStagePE(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	dos := make([]byte, 128)
	copy(dos, "MZ")
	binary.LittleEndian.PutUint32(dos[0x3c:], 128)
	b.Write(dos)
	b.WriteString("PE\x00\x00")
	if binary.Write(&b, binary.LittleEndian, pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, SizeOfOptionalHeader: 240, Characteristics: pe.IMAGE_FILE_EXECUTABLE_IMAGE}) != nil {
		t.Fatal("COFF")
	}
	if binary.Write(&b, binary.LittleEndian, pe.OptionalHeader64{Magic: 0x20b, NumberOfRvaAndSizes: 16}) != nil {
		t.Fatal("PE")
	}
	return b.Bytes()
}
func stageDescriptor(t *testing.T, key ed25519.PrivateKey, version string, body []byte, declared int64) []byte {
	t.Helper()
	hash := sha256.Sum256(body)
	if declared == 0 {
		declared = int64(len(body))
	}
	m := release.Manifest{Schema: 2, Component: "agent", Version: version, Architecture: "amd64", Size: declared, SHA256: hex.EncodeToString(hash[:]), MinSpoolSchema: 3, MaxSpoolSchema: 3, ManagedStateSchema: 1}
	message := fmt.Sprintf("CRMF/release-admission/v2\x00%d\n%s\n%s\n%s\n%d\n%s\n%d\n%d\n%d\n", m.Schema, m.Component, m.Version, m.Architecture, m.Size, m.SHA256, m.MinSpoolSchema, m.MaxSpoolSchema, m.ManagedStateSchema)
	m.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte(message)))
	raw, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

type unreadBody struct{ calls int }

func (r *unreadBody) Read([]byte) (int, error) { r.calls++; return 0, io.EOF }
func stageOne(t *testing.T, s *Stager, key ed25519.PrivateKey, version string) Staged {
	t.Helper()
	body := minimalStagePE(t)
	record, e := s.Stage(ctx, stageDescriptor(t, key, version, body, 0), bytes.NewReader(body), "1.0.0")
	if e != nil {
		t.Fatal(e)
	}
	return record
}
func TestStagingValidatesBeforeReadingAndKeepsPrivateUntilExplicitPublish(t *testing.T) {
	s, key := stagingFixture(t)
	body := minimalStagePE(t)
	raw := stageDescriptor(t, key, "1.1.0", body, 0)
	reader := &unreadBody{}
	bad := bytes.Replace(raw, []byte("1.1.0"), []byte("1.2.0"), 1)
	if _, e := s.Stage(ctx, bad, reader, "1.0.0"); e == nil || reader.calls != 0 {
		t.Fatal("unauthenticated bytes read")
	}
	list, e := s.Inspect(ctx)
	if e != nil || len(list) != 0 {
		t.Fatal("invalid descriptor reserved storage", e)
	}
	record := stageOne(t, s, key, "1.1.0")
	dir := filepath.Join(s.config.CodeRoot, "1.1.0")
	for _, path := range []string{dir, filepath.Join(dir, "agent.exe"), filepath.Join(dir, "release.json")} {
		if privatefs.CheckSystem(path) != nil || privatefs.CheckPublicCode(path) == nil {
			t.Fatal("unverified publication", path)
		}
	}
	if _, e = s.Published(ctx, record.ID); e == nil {
		t.Fatal("sealed is not published")
	}
	admitted, e := s.Publish(ctx, record.ID)
	if e != nil || admitted.Image() != record.Image {
		t.Fatal("publish", e)
	}
	if _, e = s.Published(ctx, record.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Publish(ctx, record.ID); e == nil {
		t.Fatal("publication repeated")
	}
	if privatefs.CheckSystem(filepath.Join(s.root, "catalog.db")) != nil {
		t.Fatal("journal permission broadened")
	}
	meta, code, binding, pub, arch := s.root, s.config.CodeRoot, s.config.Binding, s.public, s.config.Architecture
	if s.Close() != nil {
		t.Fatal("close")
	}
	again, e := OpenStager(ctx, meta, code, binding, pub, arch)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = again.Close() }()
	again.authenticode = func(string) error { return nil }
	got, e := again.Published(ctx, record.ID)
	if e != nil || got.Image() != record.Image {
		t.Fatal("original staged image lost", e)
	}
	if _, e = again.Stage(ctx, raw, reader, "1.0.0"); e == nil || reader.calls != 0 {
		t.Fatal("sealed version overwritten/re-read")
	}
}
func TestStagingFailuresPreserveReservationBytesAndNeverResume(t *testing.T) {
	for _, failure := range []string{"short", "extra", "hash", "PE", "trust", "cancel"} {
		t.Run(failure, func(t *testing.T) {
			s, key := stagingFixture(t)
			body := minimalStagePE(t)
			raw := stageDescriptor(t, key, "1.1.0", body, 0)
			input := bytes.Clone(body)
			callctx := ctx
			switch failure {
			case "short":
				input = input[:len(input)-1]
			case "extra":
				input = append(input, 42)
			case "hash":
				input[len(input)-1] ^= 1
			case "PE":
				input = []byte("not PE")
				raw = stageDescriptor(t, key, "1.1.0", input, 0)
			case "trust":
				s.authenticode = release.Authenticode
			case "cancel":
				c, cancel := context.WithCancel(ctx)
				callctx = c
				cancel()
			}
			if _, e := s.Stage(callctx, raw, bytes.NewReader(input), "1.0.0"); e == nil {
				t.Fatal("failed artifact sealed")
			}
			rows, e := s.Inspect(ctx)
			if e != nil {
				t.Fatal(e)
			}
			if failure == "cancel" {
				if len(rows) != 0 {
					t.Fatal("cancelled before intent reserved")
				}
				return
			}
			if len(rows) != 1 || rows[0].Phase != "receiving" {
				t.Fatal("reservation lost", rows)
			}
			file := filepath.Join(s.config.CodeRoot, "1.1.0", "agent.exe")
			st, e := os.Stat(file)
			if e != nil || st.Size() > int64(len(body)) {
				t.Fatal("payload exceeded bounded storage", e)
			}
			if privatefs.CheckSystem(file) != nil || privatefs.CheckPublicCode(file) == nil {
				t.Fatal("failed payload exposed")
			}
			probe := &unreadBody{}
			if _, e = s.Stage(ctx, raw, probe, "1.0.0"); e == nil || probe.calls != 0 {
				t.Fatal("failed version retried")
			}
		})
	}
}
func TestStagingPublicationLossNeedsCompletePositiveEvidence(t *testing.T) {
	for count := 0; count <= 3; count++ {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			s, key := stagingFixture(t)
			r := stageOne(t, s, key, "1.1.0")
			dir := filepath.Join(s.config.CodeRoot, "1.1.0")
			if s.phase(ctx, r.ID, "sealed", "publish_attempted") != nil {
				t.Fatal("intent")
			}
			paths := []string{filepath.Join(dir, "agent.exe"), filepath.Join(dir, "release.json"), dir}
			for _, path := range paths[:count] {
				if privatefs.PublishCode(path) != nil {
					t.Fatal("synthetic publication")
				}
			}
			if _, e := s.Publish(ctx, r.ID); e == nil {
				t.Fatal("uncertain publication repeated")
			}
			_, e := s.ConfirmPublished(ctx, r.ID)
			if count == 3 {
				if e != nil {
					t.Fatal(e)
				}
			} else if e == nil {
				t.Fatal("partial publication adopted")
			}
			for _, path := range paths[count:] {
				if privatefs.CheckSystem(path) != nil {
					t.Fatal("reconciliation changed ACL")
				}
			}
		})
	}
}
func TestStagingQuotasChargeIncompleteAnnouncementsForever(t *testing.T) {
	s, key := stagingFixture(t)
	body := minimalStagePE(t)
	for i := 1; i <= 2; i++ {
		raw := stageDescriptor(t, key, fmt.Sprintf("1.%d.0", i), body, release.MaxArtifactBytes)
		if _, e := s.Stage(ctx, raw, bytes.NewReader(nil), "1.0.0"); e == nil {
			t.Fatal("short huge body")
		}
	}
	probe := &unreadBody{}
	if _, e := s.Stage(ctx, stageDescriptor(t, key, "1.3.0", body, release.MaxArtifactBytes), probe, "1.0.0"); e == nil || probe.calls != 0 {
		t.Fatal("reservation budget bypassed")
	}
}
func TestStagingOriginalBindingsAndLeaseCannotBeAdopted(t *testing.T) {
	s, _ := stagingFixture(t)
	if _, e := OpenStager(ctx, s.root, s.config.CodeRoot, s.config.Binding, s.public, "amd64"); e == nil {
		t.Fatal("parallel lease")
	}
	meta, code, binding, pub := s.root, s.config.CodeRoot, s.config.Binding, bytes.Clone(s.public)
	if s.Close() != nil {
		t.Fatal("close")
	}
	for _, changed := range []string{"binding", "key", "arch"} {
		key := bytes.Clone(pub)
		b := binding
		arch := "amd64"
		switch changed {
		case "binding":
			b = strings.Repeat("c", 64)
		case "key":
			key[0] ^= 1
		case "arch":
			arch = "386"
		}
		if _, e := OpenStager(ctx, meta, code, b, key, arch); e == nil {
			t.Fatal("changed binding adopted", changed)
		}
	}
	if os.Remove(filepath.Join(meta, "catalog.db")) != nil {
		t.Fatal("owned fixture remove")
	}
	if _, e := OpenStager(ctx, meta, code, binding, pub, "amd64"); e == nil {
		t.Fatal("missing original database adopted")
	}
	if _, e := os.Stat(filepath.Join(meta, "catalog.db")); !os.IsNotExist(e) {
		t.Fatal("replacement database created")
	}
}
