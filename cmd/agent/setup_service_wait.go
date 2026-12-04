package main

import (
	"context"
	"errors"
	"time"
)

// SCM may leave a failed first start stopped for 60 seconds before recovery.
// Only Running (reported after the acknowledged heartbeat) confirms startup.
func waitSetupService(ctx context.Context, running func() (bool, error), now func() time.Time, pause func(context.Context) error) error {
	deadline := now().Add(90 * time.Second)
	for now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		ready, err := running()
		if err != nil {
			return err
		}
		if ready {
			return nil
		}
		if err = pause(ctx); err != nil {
			return err
		}
	}
	return errors.New("service start timeout")
}
