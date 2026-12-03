//go:build windows

package update

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// WindowsController controls ONLY the preexisting, dedicated CRMFAgent service.
// No create/delete/adopt/account changes, shell, secret or arbitrary executable.
// It is not exposed by the CLI or installed by MSI in this increment.
type WindowsController struct {
	manager      *mgr.Mgr
	service      *mgr.Service
	root         string
	installation uuid.UUID
	binding      string
	images       map[Image]AdmittedImage
}

func NewWindowsController(ctx context.Context, root string, installation uuid.UUID, images []AdmittedImage) (*WindowsController, error) {
	if ctx.Err() != nil || !windows.GetCurrentProcessToken().IsElevated() || !filepath.IsAbs(root) || privatefs.Check(root) != nil || installation == uuid.Nil || len(images) < 1 || len(images) > 32 {
		return nil, ErrUncertain
	}
	c := &WindowsController{root: filepath.Clean(root), installation: installation, images: map[Image]AdmittedImage{}}
	c.binding = serviceBinding(c.root, installation)
	for _, a := range images {
		if !bytes.Equal(a.public, images[0].public) || !a.image.valid() || a.verify(ctx) != nil {
			return nil, ErrUncertain
		}
		if _, ok := c.images[a.image]; ok {
			return nil, ErrUncertain
		}
		for _, previous := range c.images {
			if strings.EqualFold(previous.path, a.path) {
				return nil, ErrUncertain
			}
		}
		c.images[a.image] = a
	}
	m, e := mgr.Connect()
	if e != nil {
		return nil, ErrUncertain
	}
	c.manager = m
	service, e := m.OpenService("CRMFAgent")
	if e != nil {
		_ = m.Disconnect()
		return nil, ErrUncertain
	}
	c.service = service
	if _, e = c.Observe(ctx); e != nil {
		_ = c.Close()
		return nil, ErrUncertain
	}
	return c, nil
}
func (c *WindowsController) Close() error {
	a := c.service.Close()
	b := c.manager.Disconnect()
	if a != nil || b != nil {
		return ErrUncertain
	}
	return nil
}
func (c *WindowsController) Observe(ctx context.Context) (Observation, error) {
	var zero Observation
	if ctx.Err() != nil {
		return zero, ErrUncertain
	}
	config, e := c.service.Config()
	if e != nil || config.ServiceType != windows.SERVICE_WIN32_OWN_PROCESS || !strings.EqualFold(config.ServiceStartName, `NT SERVICE\CRMFAgent`) || config.StartType != mgr.StartManual && config.StartType != mgr.StartAutomatic || len(config.Dependencies) != 0 {
		return zero, ErrUncertain
	}
	args, e := windows.DecomposeCommandLine(config.BinaryPathName)
	if e != nil || len(args) != 4 && len(args) != 6 || args[1] != "service" || args[2] != "--state" || !strings.EqualFold(filepath.Clean(args[3]), c.root) {
		return zero, ErrUncertain
	}
	var trial uuid.UUID
	if len(args) == 6 {
		trial, e = uuid.Parse(args[5])
		if e != nil || trial == uuid.Nil || trial.String() != args[5] || args[4] != "--update-trial" {
			return zero, ErrUncertain
		}
	}
	var selected Selection
	found := false
	for image, a := range c.images {
		if strings.EqualFold(filepath.Clean(args[0]), a.path) {
			selected = Selection{Image: image, Trial: trial}
			found = true
			break
		}
	}
	if !found {
		return zero, ErrUncertain
	}
	state, e := c.service.Query()
	if e != nil || state.State != svc.Stopped && state.State != svc.Running {
		return zero, ErrUncertain
	}
	return Observation{Binding: c.binding, Selected: selected, Running: state.State == svc.Running}, nil
}
func (c *WindowsController) Check(ctx context.Context, image Image) error {
	if managed.CheckUpdateCompatibility(ctx, c.root, c.installation) != nil {
		return ErrUncertain
	}
	a, ok := c.images[image]
	if !ok {
		return ErrUncertain
	}
	return a.verify(ctx)
}
func (c *WindowsController) exact(ctx context.Context, selected Selection, running bool) bool {
	o, e := c.Observe(ctx)
	return e == nil && o.Binding == c.binding && o.Selected == selected && o.Running == running && c.Check(ctx, selected.Image) == nil
}
func (c *WindowsController) wait(ctx context.Context, state svc.State) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	timer := time.NewTicker(100 * time.Millisecond)
	defer timer.Stop()
	for {
		st, e := c.service.Query()
		if e != nil {
			return ErrUncertain
		}
		if st.State == state {
			return nil
		}
		select {
		case <-ctx.Done():
			return ErrUncertain
		case <-timer.C:
		}
	}
}
func (c *WindowsController) Stop(ctx context.Context, selected Selection) error {
	if !c.exact(ctx, selected, true) || ctx.Err() != nil {
		return ErrUncertain
	}
	if _, e := c.service.Control(svc.Stop); e != nil {
		return ErrUncertain
	}
	return c.wait(ctx, svc.Stopped)
}
func (c *WindowsController) Select(ctx context.Context, from, to Selection) error {
	if !c.exact(ctx, from, false) || c.Check(ctx, to.Image) != nil || ctx.Err() != nil || to.Trial == uuid.Nil {
		return ErrUncertain
	}
	if managed.CheckUpdateCompatibility(ctx, c.root, c.installation) != nil || !c.exact(ctx, from, false) {
		return ErrUncertain
	}
	a := c.images[to.Image]
	command := windows.ComposeCommandLine([]string{a.path, "service", "--state", c.root, "--update-trial", to.Trial.String()})
	p, e := windows.UTF16PtrFromString(command)
	if e != nil {
		return ErrUncertain
	}
	if windows.ChangeServiceConfig(c.service.Handle, windows.SERVICE_NO_CHANGE, windows.SERVICE_NO_CHANGE, windows.SERVICE_NO_CHANGE, p, nil, nil, nil, nil, nil, nil) != nil {
		return ErrUncertain
	}
	return nil
}
func (c *WindowsController) Start(ctx context.Context, selected Selection) error {
	if !c.exact(ctx, selected, false) || ctx.Err() != nil {
		return ErrUncertain
	}
	if c.service.Start() != nil {
		return ErrUncertain
	}
	return c.wait(ctx, svc.Running)
}
func (c *WindowsController) Healthy(ctx context.Context, selected Selection) (bool, error) {
	if selected.Trial == uuid.Nil || c.Check(ctx, selected.Image) != nil {
		return false, ErrUncertain
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	timer := time.NewTicker(250 * time.Millisecond)
	defer timer.Stop()
	for {
		observed, err := c.Observe(ctx)
		if err != nil || observed.Selected != selected || !observed.Running {
			return false, ErrUncertain
		}
		before, e := c.service.Query()
		if e != nil || before.ProcessId == 0 {
			return false, ErrUncertain
		}
		stamp, e := managed.ProcessStamp(before.ProcessId)
		if e != nil {
			return false, ErrUncertain
		}
		ok, e := managed.StartupObserved(ctx, c.root, c.installation, selected.Trial, selected.Image.Version, before.ProcessId, stamp)
		if e != nil {
			return false, ErrUncertain
		}
		after, e := c.service.Query()
		if e != nil || after.ProcessId != before.ProcessId || after.State != svc.Running {
			return false, ErrUncertain
		}
		if ok {
			return true, nil
		}
		select {
		case <-ctx.Done():
			if ctx.Err() == context.DeadlineExceeded {
				return false, nil
			}
			return false, ErrUncertain
		case <-timer.C:
		}
	}
}
