package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/google/uuid"
)

type runtimeFixtureController struct{ *fixtureController }

func (*runtimeFixtureController) Close() error { return nil }
func runtimeFixture(t *testing.T) (*Runtime, runtimePolicy, ed25519.PrivateKey, *runtimeFixtureController) {
	t.Helper()
	base := t.TempDir()
	public, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	installed := filepath.Join(base, "installed")
	if privatefs.CreateSystem(installed) != nil {
		t.Fatal("private baseline directory")
	}
	body := minimalStagePE(t)
	binary := filepath.Join(installed, "agent.exe")
	manifest := filepath.Join(installed, "release.json")
	if writeStageFile(binary, body) != nil || writeStageFile(manifest, stageDescriptor(t, key, "1.0.0", body, 0)) != nil {
		t.Fatal("baseline files")
	}
	i := Installation{filepath.Join(base, "agent"), uuid.New(), binary, manifest, filepath.Join(base, "versions")}
	a, e := admitWith(ctx, binary, manifest, public, func(string) error { return nil })
	if e != nil {
		t.Fatal(e)
	}
	c := &runtimeFixtureController{&fixtureController{observation: Observation{Binding: serviceBinding(i.AgentState, i.InstallationID), Selected: Selection{Image: a.image}, Running: true}, healthy: true}}
	policy := runtimePolicy{trust: func(string) error { return nil }, compatible: func(context.Context, string, uuid.UUID) error { return nil }, controller: func(_ context.Context, root string, id uuid.UUID, images []AdmittedImage) (runtimeController, error) {
		if root != i.AgentState || id != i.InstallationID || len(images) < 1 {
			return nil, ErrUncertain
		}
		found := false
		for _, image := range images {
			if image.verifyWith(ctx, func(string) error { return nil }) != nil {
				return nil, ErrUncertain
			}
			if image.image == c.observation.Selected.Image {
				found = true
			}
		}
		if !found {
			return nil, ErrUncertain
		}
		return c, nil
	}}
	r, e := createRuntime(ctx, RuntimeRoot(i.AgentState, i.InstallationID), i, public, policy)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		clear(key)
		if !r.closed {
			if err := r.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	return r, policy, key, c
}
func runtimeTarget(t *testing.T, r *Runtime, key ed25519.PrivateKey) Staged {
	t.Helper()
	body := minimalStagePE(t)
	staged, e := r.Stage(ctx, stageDescriptor(t, key, "1.1.0", body, 0), bytes.NewReader(body))
	if e != nil {
		t.Fatal(e)
	}
	return staged
}
func TestRuntimePinsOriginalInstallationAndExecutesOnlyPublishedRelease(t *testing.T) {
	r, policy, key, c := runtimeFixture(t)
	staged := runtimeTarget(t, r, key)
	if _, e := r.Prepare(ctx, staged.ID); e == nil || len(c.calls) != 0 {
		t.Fatal("unpublished image selected")
	}
	if r.Publish(ctx, staged.ID, false) != nil {
		t.Fatal("publication")
	}
	p, e := r.Prepare(ctx, staged.ID)
	if e != nil || p.Binding != r.config.Binding || len(c.calls) != 0 {
		t.Fatal("prepare", e)
	}
	root, public := r.root, bytes.Clone(r.public)
	if r.Close() != nil {
		t.Fatal("close")
	}
	reopened, e := openRuntime(ctx, root, public, policy)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = reopened.Close() }()
	got, _, e := reopened.Status(ctx)
	if e != nil || got != p {
		t.Fatal("original plan not reopened", e)
	}
	if reopened.Run(ctx, "apply") != nil {
		t.Fatal("apply")
	}
	got, _, e = reopened.Status(ctx)
	if e != nil || got.Stage != "confirmed" || c.observation.Selected != p.Target || len(c.calls) != 3 {
		t.Fatal("application not confirmed", e)
	}
	if reopened.Run(ctx, "apply") != nil || len(c.calls) != 3 {
		t.Fatal("terminal effects replayed")
	}
	if reopened.Run(ctx, "unsupported") == nil || len(c.calls) != 3 {
		t.Fatal("arbitrary action")
	}
	if _, e = createRuntime(ctx, root, reopened.config.Installation, public, policy); e == nil {
		t.Fatal("original runtime replaced")
	}
}
func TestRuntimePreservesUncertainEffectsAcrossReopen(t *testing.T) {
	r, policy, key, c := runtimeFixture(t)
	target := runtimeTarget(t, r, key)
	if r.Publish(ctx, target.ID, false) != nil {
		t.Fatal("publish")
	}
	if _, e := r.Prepare(ctx, target.ID); e != nil {
		t.Fatal(e)
	}
	c.fail = "select"
	if r.Run(ctx, "apply") == nil {
		t.Fatal("lost selection response accepted")
	}
	root, public := r.root, bytes.Clone(r.public)
	if r.Close() != nil {
		t.Fatal("close")
	}
	reopened, e := openRuntime(ctx, root, public, policy)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = reopened.Close() }()
	if reopened.Run(ctx, "apply") == nil || len(c.calls) != 2 {
		t.Fatal("uncertain selection repeated")
	}
	if reopened.Run(ctx, "reconcile") != nil || len(c.calls) != 2 {
		t.Fatal("positive observation not acknowledged")
	}
	c.fail = ""
	if reopened.Run(ctx, "apply") != nil || len(c.calls) != 3 {
		t.Fatal("original plan not continued")
	}
}
func TestRuntimeHealthFailureAllowsExplicitOriginalRollback(t *testing.T) {
	r, _, key, c := runtimeFixture(t)
	target := runtimeTarget(t, r, key)
	if r.Publish(ctx, target.ID, false) != nil {
		t.Fatal("publish")
	}
	plan, e := r.Prepare(ctx, target.ID)
	if e != nil {
		t.Fatal(e)
	}
	c.healthy = false
	if !errors.Is(r.Run(ctx, "apply"), ErrHealth) || c.observation.Selected != plan.Target || len(c.calls) != 3 {
		t.Fatal("health uncertainty hidden")
	}
	c.healthy = true
	if r.Run(ctx, "rollback") != nil || c.observation.Selected != plan.Rollback || len(c.calls) != 6 {
		t.Fatal("rollback not original")
	}
	if r.Run(ctx, "rollback") != nil || len(c.calls) != 6 {
		t.Fatal("rollback replay")
	}
	body := minimalStagePE(t)
	if _, e = r.Stage(ctx, stageDescriptor(t, key, "1.0.5", body, 0), bytes.NewReader(body)); e == nil {
		t.Fatal("high-water fence bypassed after rollback")
	}
}
func TestRuntimeMissingChangedOrForeignOriginalsNeverRecreated(t *testing.T) {
	for _, mode := range []string{"config", "journal", "staging", "key", "orphan", "wrong-root"} {
		t.Run(mode, func(t *testing.T) {
			r, policy, _, _ := runtimeFixture(t)
			root, public := r.root, bytes.Clone(r.public)
			if r.Close() != nil {
				t.Fatal("close")
			}
			switch mode {
			case "config":
				if os.Remove(filepath.Join(root, "runtime.json")) != nil {
					t.Fatal("remove fixture")
				}
			case "journal":
				if os.Remove(filepath.Join(root, "journal", "updates.db")) != nil {
					t.Fatal("remove fixture")
				}
			case "staging":
				if os.Remove(filepath.Join(root, "staging", "catalog.db")) != nil {
					t.Fatal("remove fixture")
				}
			case "key":
				public[0] ^= 1
			case "orphan":
				if writeStageFile(filepath.Join(root, "orphan"), []byte("synthetic")) != nil {
					t.Fatal("orphan fixture")
				}
			case "wrong-root":
				other := root + "-other"
				if os.Rename(root, other) != nil {
					t.Fatal("move fixture")
				}
				root = other
			}
			if got, e := openRuntime(ctx, root, public, policy); e == nil {
				_ = got.Close()
				t.Fatal("missing/foreign originals accepted")
			}
			if mode == "journal" {
				if _, e := os.Stat(filepath.Join(root, "journal", "updates.db")); !os.IsNotExist(e) {
					t.Fatal("missing journal recreated")
				}
			}
		})
	}
}
func TestRuntimeRechecksConfigurationAndCompatibilityBeforeEffects(t *testing.T) {
	for _, mode := range []string{"profile", "compatibility", "baseline"} {
		t.Run(mode, func(t *testing.T) {
			r, _, key, c := runtimeFixture(t)
			target := runtimeTarget(t, r, key)
			if r.Publish(ctx, target.ID, false) != nil {
				t.Fatal("publish")
			}
			if _, e := r.Prepare(ctx, target.ID); e != nil {
				t.Fatal(e)
			}
			switch mode {
			case "profile":
				if os.WriteFile(filepath.Join(r.root, "runtime.json"), []byte("{}"), 0600) != nil {
					t.Fatal("fixture tamper")
				}
			case "baseline":
				if os.WriteFile(r.config.Installation.BaselineExecutable, []byte("bad"), 0600) != nil {
					t.Fatal("fixture tamper")
				}
			case "compatibility":
				r.policy.compatible = func(context.Context, string, uuid.UUID) error { return ErrUncertain }
			}
			if r.Run(ctx, "apply") == nil || len(c.calls) != 0 {
				t.Fatal("changed original caused service effect")
			}
		})
	}
}
