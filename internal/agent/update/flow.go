package update

import (
	"context"
	"github.com/google/uuid"
)

var forward = []string{"prepared", "stop_attempted", "stopped", "select_attempted", "selected", "start_attempted", "started"}
var backward = []string{"started", "rollback_stop_attempted", "rollback_stopped", "rollback_select_attempted", "rollback_selected", "rollback_start_attempted", "rollback_started"}

func observation(ctx context.Context, c Controller, p Plan, selected Selection, running bool) bool {
	o, e := c.Observe(ctx)
	return e == nil && o.Binding == p.Binding && o.Selected == selected && o.Running == running
}
func (s *Store) load(ctx context.Context, c Controller) (Plan, error) {
	if !s.ready() || c == nil {
		return Plan{}, ErrUncertain
	}
	p, e := s.status(ctx)
	if e != nil || p.ID == uuid.Nil {
		return Plan{}, ErrUncertain
	}
	binding, active, _, e := s.settings(ctx)
	expected := p.Before.Image
	if p.Stage == "confirmed" {
		expected = p.Target.Image
	}
	if e != nil || binding != p.Binding || active != expected || c.Check(ctx, p.Before.Image) != nil || c.Check(ctx, p.Target.Image) != nil {
		return Plan{}, ErrUncertain
	}
	return p, nil
}

// Apply advances ONLY acknowledged states. An attempted operation is never
// repeated, even if the previous call returned an error or the process died.
// Lack of health leaves the new image selected; Rollback is explicit and bounded
// by the same durable intent discipline. Neither operation touches agent data.
func (s *Store) Apply(ctx context.Context, c Controller) error    { return s.run(ctx, c, false) }
func (s *Store) Rollback(ctx context.Context, c Controller) error { return s.run(ctx, c, true) }
func (s *Store) run(ctx context.Context, c Controller, rollback bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, e := s.load(ctx, c)
	if e != nil {
		return e
	}
	states := forward
	from, to := p.Before, p.Target
	terminal := "confirmed"
	if rollback {
		states = backward
		from, to = p.Target, p.Rollback
		terminal = "rolled_back"
	}
	if p.Stage == terminal {
		if !observation(ctx, c, p, to, true) {
			return ErrUncertain
		}
		return nil
	}
	for {
		index := -1
		for i, stage := range states {
			if p.Stage == stage {
				index = i
				break
			}
		}
		if index < 0 || index%2 != 0 {
			return ErrUncertain
		}
		if index == 6 {
			if !observation(ctx, c, p, to, true) {
				return ErrUncertain
			}
			healthy, err := c.Healthy(ctx, to)
			if err != nil {
				return ErrUncertain
			}
			if !healthy {
				return ErrHealth
			}
			if !observation(ctx, c, p, to, true) {
				return ErrUncertain
			}
			return s.transition(ctx, &p, terminal, &to.Image)
		}
		selected := from
		if index == 4 {
			selected = to
		}
		obs, err := c.Observe(ctx)
		if err != nil || obs.Binding != p.Binding || obs.Selected != selected || index != 0 && obs.Running {
			return ErrUncertain
		}
		if err = s.transition(ctx, &p, states[index+1], nil); err != nil {
			return err
		}
		switch index {
		case 0:
			if obs.Running {
				err = c.Stop(ctx, from)
			}
		case 2:
			err = c.Select(ctx, from, to)
		case 4:
			err = c.Start(ctx, to)
		}
		if err != nil {
			return ErrUncertain
		}
		expected := from
		if index >= 2 {
			expected = to
		}
		if !observation(ctx, c, p, expected, index == 4) {
			return ErrUncertain
		}
		if err = s.transition(ctx, &p, states[index+2], nil); err != nil {
			return err
		}
	}
}

// Reconcile performs NO service writes. Only a positive exact observation can
// acknowledge an uncertain Stop/Select/Start. Otherwise preserve and stop.
func (s *Store) Reconcile(ctx context.Context, c Controller) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, e := s.load(ctx, c)
	if e != nil {
		return e
	}
	var selected Selection
	var running bool
	var next string
	switch p.Stage {
	case "stop_attempted":
		selected = p.Before
		next = "stopped"
	case "select_attempted":
		selected = p.Target
		next = "selected"
	case "start_attempted":
		selected = p.Target
		running = true
		next = "started"
	case "rollback_stop_attempted":
		selected = p.Target
		next = "rollback_stopped"
	case "rollback_select_attempted":
		selected = p.Rollback
		next = "rollback_selected"
	case "rollback_start_attempted":
		selected = p.Rollback
		running = true
		next = "rollback_started"
	default:
		return ErrUncertain
	}
	if !observation(ctx, c, p, selected, running) {
		return ErrUncertain
	}
	return s.transition(ctx, &p, next, nil)
}
