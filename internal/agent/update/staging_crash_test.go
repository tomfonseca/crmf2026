package update

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/google/uuid"
)

type stageExitFixture struct {
	Meta, Code, Binding, Public, ID string
	Count                           int
}

func TestStagingPublicationIntentSurvivesUncleanProcessExit(t *testing.T) {
	const flag = "CRMF_STAGING_EXIT_FIXTURE"
	if raw := os.Getenv(flag); raw != "" {
		var fixture stageExitFixture
		if json.Unmarshal([]byte(raw), &fixture) != nil {
			os.Exit(81)
		}
		key, e := base64.RawURLEncoding.Strict().DecodeString(fixture.Public)
		if e != nil {
			os.Exit(82)
		}
		id, e := uuid.Parse(fixture.ID)
		if e != nil {
			os.Exit(83)
		}
		s, e := OpenStager(ctx, fixture.Meta, fixture.Code, fixture.Binding, key, "amd64")
		if e != nil {
			os.Exit(84)
		}
		if s.phase(ctx, id, "sealed", "publish_attempted") != nil {
			os.Exit(85)
		}
		dir := filepath.Join(fixture.Code, "1.1.0")
		paths := []string{filepath.Join(dir, "agent.exe"), filepath.Join(dir, "release.json"), dir}
		if fixture.Count != 1 && fixture.Count != 3 {
			os.Exit(86)
		}
		for _, path := range paths[:fixture.Count] {
			if privatefs.PublishCode(path) != nil {
				os.Exit(87)
			}
		}
		os.Exit(73) // no Store.Close, normal defers or lease release path
	}
	for _, count := range []int{1, 3} {
		t.Run(string(rune('0'+count)), func(t *testing.T) {
			s, key := stagingFixture(t)
			r := stageOne(t, s, key, "1.1.0")
			fixture := stageExitFixture{s.root, s.config.CodeRoot, s.config.Binding, base64.RawURLEncoding.EncodeToString(s.public), r.ID.String(), count}
			raw, e := json.Marshal(fixture)
			if e != nil {
				t.Fatal(e)
			}
			if s.Close() != nil {
				t.Fatal("close parent")
			}
			child := exec.Command(os.Args[0], "-test.run=^TestStagingPublicationIntentSurvivesUncleanProcessExit$")
			child.Env = append(os.Environ(), flag+"="+string(raw))
			e = child.Run()
			exit, ok := e.(*exec.ExitError)
			if !ok || exit.ExitCode() != 73 {
				t.Fatal("fixture exit", e)
			}
			again, e := OpenStager(ctx, fixture.Meta, fixture.Code, fixture.Binding, s.public, "amd64")
			if e != nil {
				t.Fatal(e)
			}
			defer func() { _ = again.Close() }()
			again.authenticode = func(string) error { return nil }
			rows, e := again.Inspect(ctx)
			if e != nil || len(rows) != 1 || rows[0].ID != r.ID || rows[0].Phase != "publish_attempted" {
				t.Fatal("original intent lost", e)
			}
			if _, e = again.Publish(ctx, r.ID); e == nil {
				t.Fatal("repeated publication after exit")
			}
			_, e = again.ConfirmPublished(ctx, r.ID)
			if count == 3 && e != nil || count == 1 && e == nil {
				t.Fatal("wrong publication reconciliation", e)
			}
		})
	}
}
