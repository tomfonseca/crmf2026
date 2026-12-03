package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var ctx = context.Background()

func image(version, hash string) Image {
	return Image{Version: version, SHA256: strings.Repeat(hash, 64), Bytes: 123, Architecture: "amd64", ManagedSchema: 1, SpoolSchema: 3}
}

type fixtureController struct {
	observation  Observation
	calls        []string
	fail         string
	beforeEffect bool
	healthy      bool
	wrongBinding bool
}

func (c *fixtureController) Observe(context.Context) (Observation, error) {
	o := c.observation
	if c.wrongBinding {
		o.Binding = strings.Repeat("f", 64)
	}
	return o, nil
}
func (c *fixtureController) Check(_ context.Context, i Image) error {
	if !i.valid() {
		return ErrUncertain
	}
	return nil
}
func (c *fixtureController) effect(op string, change func()) error {
	c.calls = append(c.calls, op)
	if c.fail == op && c.beforeEffect {
		return ErrUncertain
	}
	change()
	if c.fail == op {
		return ErrUncertain
	}
	return nil
}
func (c *fixtureController) Stop(_ context.Context, s Selection) error {
	if c.observation.Selected != s {
		return ErrUncertain
	}
	return c.effect("stop", func() { c.observation.Running = false })
}
func (c *fixtureController) Select(_ context.Context, from, to Selection) error {
	if c.observation.Selected != from || c.observation.Running {
		return ErrUncertain
	}
	return c.effect("select", func() { c.observation.Selected = to })
}
func (c *fixtureController) Start(_ context.Context, s Selection) error {
	if c.observation.Selected != s || c.observation.Running {
		return ErrUncertain
	}
	return c.effect("start", func() { c.observation.Running = true })
}
func (c *fixtureController) Healthy(_ context.Context, s Selection) (bool, error) {
	return c.healthy && s == c.observation.Selected, nil
}
func fixture(t *testing.T) (*Store, *fixtureController, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "updater")
	binding := strings.Repeat("b", 64)
	old := image("1.0.0", "1")
	s, e := Create(ctx, root, binding, old)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if !s.closed {
			if err := s.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	return s, &fixtureController{observation: Observation{Binding: binding, Selected: Selection{Image: old}, Running: true}, healthy: true}, root
}
func status(t *testing.T, s *Store, stage string) Plan {
	t.Helper()
	p, e := s.Status(ctx)
	if e != nil || p.Stage != stage {
		t.Fatalf("status %+v %v; want %s", p, e, stage)
	}
	return p
}
func TestApplyPreservesBaselineAndFencesVersions(t *testing.T) {
	s, c, _ := fixture(t)
	p, e := s.Prepare(ctx, c, image("1.1.0", "2"))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Apply(ctx, c); e != nil {
		t.Fatal(e)
	}
	got := status(t, s, "confirmed")
	if got.Before != p.Before || got.Target != p.Target {
		t.Fatal("plan mutated")
	}
	if strings.Join(c.calls, ",") != "stop,select,start" {
		t.Fatal(c.calls)
	}
	if e = s.Apply(ctx, c); e != nil || len(c.calls) != 3 {
		t.Fatal("terminal apply repeated effects", e, c.calls)
	}
	if _, e = s.Prepare(ctx, c, image("1.1.0", "3")); e == nil {
		t.Fatal("same version admitted")
	}
	if _, e = s.Prepare(ctx, c, image("1.0.1", "4")); e == nil {
		t.Fatal("downgrade admitted")
	}
	if _, e = s.Prepare(ctx, c, image("1.2.0", "4")); e != nil {
		t.Fatal(e)
	}
}
func TestEveryLostResponseRequiresPositiveExplicitReconciliation(t *testing.T) {
	for _, op := range []string{"stop", "select", "start"} {
		for _, before := range []bool{true, false} {
			t.Run(op+map[bool]string{true: "_before", false: "_after"}[before], func(t *testing.T) {
				s, c, root := fixture(t)
				p, e := s.Prepare(ctx, c, image("1.1.0", "2"))
				if e != nil {
					t.Fatal(e)
				}
				c.fail = op
				c.beforeEffect = before
				if !errors.Is(s.Apply(ctx, c), ErrUncertain) {
					t.Fatal("lost response accepted")
				}
				n := len(c.calls)
				if !errors.Is(s.Apply(ctx, c), ErrUncertain) || len(c.calls) != n {
					t.Fatal("automatic repeat")
				}
				if s.Close() != nil {
					t.Fatal("close")
				}
				reopened, e := Open(ctx, root)
				if e != nil {
					t.Fatal(e)
				}
				defer func() { _ = reopened.Close() }()
				current, e := reopened.Status(ctx)
				if e != nil || current.ID != p.ID || current.Target.Trial != p.Target.Trial {
					t.Fatal("lost original trial/plan")
				}
				e = reopened.Reconcile(ctx, c)
				if before {
					if e == nil {
						t.Fatal("absence accepted as effect")
					}
					if len(c.calls) != n {
						t.Fatal("reconcile wrote")
					}
					return
				}
				if e != nil {
					t.Fatal(e)
				}
				c.fail = ""
				if e = reopened.Apply(ctx, c); e != nil {
					t.Fatal(e)
				}
				if strings.Join(c.calls, ",") != "stop,select,start" {
					t.Fatal("effect replayed", c.calls)
				}
			})
		}
	}
}
func TestRollbackNeedsFreshPreviousHealthAndRetainsHighWater(t *testing.T) {
	s, c, root := fixture(t)
	p, e := s.Prepare(ctx, c, image("2.0.0", "2"))
	if e != nil {
		t.Fatal(e)
	}
	c.healthy = false
	if !errors.Is(s.Apply(ctx, c), ErrHealth) {
		t.Fatal("missing health accepted")
	}
	status(t, s, "started")
	if !errors.Is(s.Rollback(ctx, c), ErrHealth) {
		t.Fatal("rollback missing health accepted")
	}
	status(t, s, "rollback_started")
	if c.observation.Selected.Image != p.Before.Image || c.observation.Selected.Trial != p.Rollback.Trial || c.observation.Selected.Trial == p.Before.Trial {
		t.Fatal("stale rollback health possible")
	}
	c.healthy = true
	if e = s.Rollback(ctx, c); e != nil {
		t.Fatal(e)
	}
	status(t, s, "rolled_back")
	if strings.Join(c.calls, ",") != "stop,select,start,stop,select,start" {
		t.Fatal(c.calls)
	}
	if s.Close() != nil {
		t.Fatal("close")
	}
	again, e := Open(ctx, root)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = again.Close() }()
	for _, v := range []string{"1.5.0", "2.0.0"} {
		if _, e = again.Prepare(ctx, c, image(v, "3")); e == nil {
			t.Fatal("failed version fence lost", v)
		}
	}
	if _, e = again.Prepare(ctx, c, image("2.0.1", "4")); e != nil {
		t.Fatal(e)
	}
}
func TestRollbackLostEffectsNeverRepeat(t *testing.T) {
	for _, op := range []string{"stop", "select", "start"} {
		t.Run(op, func(t *testing.T) {
			s, c, _ := fixture(t)
			if _, e := s.Prepare(ctx, c, image("1.1.0", "2")); e != nil {
				t.Fatal(e)
			}
			c.healthy = false
			if !errors.Is(s.Apply(ctx, c), ErrHealth) {
				t.Fatal("health")
			}
			c.fail = op
			if !errors.Is(s.Rollback(ctx, c), ErrUncertain) {
				t.Fatal("lost rollback accepted")
			}
			n := len(c.calls)
			if !errors.Is(s.Rollback(ctx, c), ErrUncertain) || len(c.calls) != n {
				t.Fatal("rollback repeated")
			}
			if e := s.Reconcile(ctx, c); e != nil {
				t.Fatal(e)
			}
			c.fail = ""
			c.healthy = true
			if e := s.Rollback(ctx, c); e != nil {
				t.Fatal(e)
			}
			if strings.Join(c.calls, ",") != "stop,select,start,stop,select,start" {
				t.Fatal(c.calls)
			}
		})
	}
}
func TestWrongBindingIncompatibleImageAndForeignSelectionRefuse(t *testing.T) {
	s, c, _ := fixture(t)
	bad := image("2.0.0", "2")
	bad.SpoolSchema = 4
	if _, e := s.Prepare(ctx, c, bad); e == nil {
		t.Fatal("incompatible reader")
	}
	c.wrongBinding = true
	if _, e := s.Prepare(ctx, c, image("2.0.0", "2")); e == nil {
		t.Fatal("wrong installation")
	}
	c.wrongBinding = false
	if _, e := s.Prepare(ctx, c, image("2.0.0", "2")); e != nil {
		t.Fatal(e)
	}
	c.observation.Selected.Image.SHA256 = strings.Repeat("e", 64)
	if s.Apply(ctx, c) == nil || len(c.calls) != 0 {
		t.Fatal("foreign SCM selection adopted")
	}
}
func TestMissingOriginalsAndExclusiveLease(t *testing.T) {
	s, _, root := fixture(t)
	if _, e := Open(ctx, root); e == nil {
		t.Fatal("parallel updater lease")
	}
	if s.Close() != nil {
		t.Fatal("close")
	}
	if os.Rename(filepath.Join(root, "updates.db"), filepath.Join(root, "preserved.db")) != nil {
		t.Fatal("rename")
	}
	if _, e := Open(ctx, root); e == nil {
		t.Fatal("missing database adopted")
	}
	if _, e := os.Stat(filepath.Join(root, "updates.db")); !os.IsNotExist(e) {
		t.Fatal("replacement database created")
	}
}
func TestJournalCapacityIsPermanent(t *testing.T) {
	s, c, _ := fixture(t)
	for i := 0; i < 32; i++ {
		target := image("1.0."+strconvI(i+1), "2")
		if _, e := s.Prepare(ctx, c, target); e != nil {
			t.Fatal(i, e)
		}
		if e := s.Apply(ctx, c); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.Prepare(ctx, c, image("2.0.0", "3")); e == nil {
		t.Fatal("permanent capacity bypassed")
	}
}
func strconvI(n int) string { return fmt.Sprintf("%d", n) }
