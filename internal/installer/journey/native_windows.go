//go:build windows

package journey

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/installer/journeywire"
	"github.com/crmf/crmf/internal/setuppublisher"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// ValidateNative is called only under the distribution's self-publisher guard.
// No path/installation/account may be selected by a GUI field or environment.
func (c Config) ValidateNative() error {
	if !c.Valid() || !windows.GetCurrentProcessToken().IsElevated() {
		return ErrJourney
	}
	pd, e := windows.KnownFolderPath(windows.FOLDERID_ProgramData, windows.KF_FLAG_DEFAULT_PATH)
	if e != nil {
		return ErrJourney
	}
	pf, e := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, windows.KF_FLAG_DEFAULT_PATH)
	if e != nil {
		return ErrJourney
	}
	for _, pair := range [][2]string{{c.ActorRoot, filepath.Join(pd, "CRMF-Installer-Journey")}, {c.Updater.StateRoot, filepath.Join(pd, "CRMF-Updater")}, {c.Agent.StateRoot, filepath.Join(pd, "CRMF")}, {c.Updater.Executable, filepath.Join(pf, "CRMF", "updater.exe")}, {c.Agent.Executable, filepath.Join(pf, "CRMF", "versions", c.Version, "agent.exe")}} {
		if pair[0] != pair[1] {
			return ErrJourney
		}
	}
	for _, root := range []string{c.ActorRoot, c.Updater.StateRoot, c.Agent.StateRoot} {
		if _, e = os.Lstat(root); e == nil {
			if checkMachine(root, root == c.Agent.StateRoot) != nil {
				return ErrJourney
			}
		} else if !os.IsNotExist(e) {
			return ErrJourney
		}
	}
	if !filepath.IsAbs(c.MSI) || filepath.Clean(c.MSI) != c.MSI || filepath.Ext(c.MSI) != ".msi" || strings.HasPrefix(c.MSI, `\\`) {
		return ErrJourney
	}
	return nil
}

// Fresh is query-only. An existing/partial actor namespace is never classified
// fresh, regardless of missing service/process/bootstrap root. Retired state is
// not scanned/adopted. A racing prepare still loses permanent CreateNew admission.
func (x *Executor) Fresh() (journeywire.Snapshot, error) {
	c := x.config
	for _, p := range []string{c.ActorRoot, c.Agent.StateRoot, c.Updater.StateRoot, filepath.Dir(c.Updater.Executable)} {
		_, e := os.Lstat(p)
		if !os.IsNotExist(e) {
			return journeywire.Snapshot{}, ErrJourney
		}
	}
	if existing, e := existingProduct(); e != nil || existing {
		return journeywire.Snapshot{}, ErrJourney
	}
	scm, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if e != nil {
		return journeywire.Snapshot{}, ErrJourney
	}
	closed := false
	defer func() {
		if !closed {
			_ = windows.CloseServiceHandle(scm)
		}
	}()
	for _, name := range []string{"CRMFAgent", "CRMFUpdater"} {
		n, _ := windows.UTF16PtrFromString(name)
		service, e := windows.OpenService(scm, n, windows.SERVICE_QUERY_STATUS)
		if e == nil {
			_ = windows.CloseServiceHandle(service)
			return journeywire.Snapshot{}, ErrJourney
		}
		if !errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return journeywire.Snapshot{}, ErrJourney
		}
	}
	if windows.CloseServiceHandle(scm) != nil {
		return journeywire.Snapshot{}, ErrJourney
	}
	closed = true
	return journeywire.Snapshot{Protocol: journeywire.Protocol, Phase: "Code", Next: journeywire.Prevalidate}, nil
}
func existingProduct() (bool, error) {
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		key, e := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, registry.ENUMERATE_SUB_KEYS|view)
		if e != nil {
			return false, ErrJourney
		}
		names, e := key.ReadSubKeyNames(-1)
		ce := key.Close()
		if e != nil || ce != nil || len(names) > 4096 {
			return false, ErrJourney
		}
		for _, name := range names {
			child, e := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\`+name, registry.QUERY_VALUE|view)
			if e != nil {
				return false, ErrJourney
			}
			display, _, e := child.GetStringValue("DisplayName")
			ce = child.Close()
			if ce != nil || e != nil && !errors.Is(e, registry.ErrNotExist) {
				return false, ErrJourney
			}
			if strings.HasPrefix(strings.ToUpper(display), "CRMF") {
				return true, nil
			}
		}
	}
	return false, nil
}
func (x *Executor) installPackage(ctx context.Context) (outcome error) {
	c := x.config
	// MSI from protected admitted staging only; content hash is not a publisher.
	if privatefs.CheckSystem(c.MSI) != nil || CheckPackageFile(c.MSI) != nil {
		return ErrJourney
	}
	guard, e := setuppublisher.AdmitWorker(ctx, c.MSI)
	if e != nil {
		return ErrJourney
	}
	defer func() {
		if guard.Close() != nil {
			outcome = ErrJourney
		}
	}()
	f, e := os.Open(c.MSI)
	if e != nil {
		return ErrJourney
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, 192*1024*1024+1))
	ce := f.Close()
	if e != nil || ce != nil || n < 1 || n > 192*1024*1024 || hex.EncodeToString(h.Sum(nil)) != c.MSISHA256 {
		return ErrJourney
	}
	system, e := windows.GetSystemDirectory()
	if e != nil {
		return ErrJourney
	}
	win, e := windows.GetWindowsDirectory()
	if e != nil {
		return ErrJourney
	}
	// NOT CommandContext: cancelling the GUI never terminates Windows Installer.
	command := exec.Command(filepath.Join(system, "msiexec.exe"), "/i", c.MSI, "/qn", "/norestart", "REBOOT=ReallySuppress")
	command.Env = []string{"PATH=" + system, "SystemRoot=" + win, "WINDIR=" + win}
	command.Dir = filepath.Dir(c.MSI)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if e = command.Start(); e != nil {
		return ErrJourney
	}
	e = command.Wait()
	if e != nil {
		var exited *exec.ExitError
		if !errors.As(e, &exited) {
			// Native wait itself failed: keep worker + actor lease + admission rooted.
			// Do NOT close/retry/kill or assert that the MSI executor has exited.
			for {
				time.Sleep(time.Hour)
			}
		}
		return ErrJourney
	}
	// Exit3010/reboot-required is deliberately NOT accepted as completed.
	if ctx.Err() != nil {
		return ErrJourney
	}
	return nil
}
