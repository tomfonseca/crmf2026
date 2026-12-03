package update

import (
	"errors"
	"testing"
)

func TestRollbackFailuresBeforeEachEffectStayUncertain(t *testing.T) {
	for _, op := range []string{"stop", "select", "start"} {
		t.Run(op, func(t *testing.T) {
			s, c, _ := fixture(t)
			if _, e := s.Prepare(ctx, c, image("1.1.0", "2")); e != nil {
				t.Fatal(e)
			}
			c.healthy = false
			if !errors.Is(s.Apply(ctx, c), ErrHealth) {
				t.Fatal("initial health")
			}
			c.fail = op
			c.beforeEffect = true
			if !errors.Is(s.Rollback(ctx, c), ErrUncertain) {
				t.Fatal("rollback before-effect failure accepted")
			}
			count := len(c.calls)
			if s.Rollback(ctx, c) == nil || len(c.calls) != count {
				t.Fatal("rollback repeated uncertain effect")
			}
			if s.Reconcile(ctx, c) == nil || len(c.calls) != count {
				t.Fatal("old state accepted as proof of effect")
			}
		})
	}
}
