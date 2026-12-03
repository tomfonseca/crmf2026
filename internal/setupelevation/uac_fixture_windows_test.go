//go:build windows

package setupelevation

// Explicit MANUAL native fixture. Never run by ordinary tests/default installer.
// Exercises the REAL UAC API with test-only file-origin verifier, no publisher
// claim, installation, protected stage, service, DB, central or credential input.
import (
	"context"
	"encoding/json"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type uacFixtureResult struct {
	Protocol                   string `json:"protocol"`
	Accepted                   bool   `json:"uac_accepted"`
	KernelPeersAndOriginalFile bool   `json:"kernel_peers_and_original_file_confirmed"`
	OriginalRootAndTreeExited  bool   `json:"original_root_and_tree_exited"`
	CustodyClosed              bool   `json:"custody_closed"`
	Hold                       bool   `json:"original_lifetime_unconfirmed_hold"`
	ProductionPublisher        bool   `json:"production_publisher_qualified"`
	ProductEffect              bool   `json:"WPF_MSI_SCM_DB_ERP_central_archive_operation"`
}

func saveFixtureNew(path string, value any) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	body = append(body, '\n')
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, we := file.Write(body)
	se := file.Sync()
	ce := file.Close()
	if n != len(body) || we != nil || se != nil || ce != nil {
		return ErrElevation
	}
	return nil
}
func manualUACChild(s session) int {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return 81
	}
	source, err := fixtureSource()
	if err != nil {
		return 82
	}
	n := &nativeCustody{proven: true}
	a := &Admission{admissionState: &admissionState{source: source, native: n}}
	if childProtocol(context.Background(), a, n, s, fixturePeer) != nil {
		a.Close()
		return 83
	}
	// NO callback/file write: current directory is protected System32 by design.
	if a.Close() != nil {
		return 84
	}
	return 0
}
func manualUACParent() int {
	self, err := os.Executable()
	if err != nil || windows.GetCurrentProcessToken().IsElevated() {
		return 85
	}
	root := filepath.Dir(self)
	if saveFixtureNew(filepath.Join(root, "uac-fixture-intent.json"), map[string]any{"protocol": "native-uac-synthetic-fixture/v1", "one_shot": true, "product_operation": false}) != nil {
		return 86
	}
	result := uacFixtureResult{Protocol: "native-uac-synthetic-fixture/v1"}
	source, err := fixtureSource()
	if err != nil {
		return 87
	}
	n := &nativeCustody{proven: true}
	a := &Admission{admissionState: &admissionState{source: source, native: n}}
	s, err := newSession(windows.GetCurrentProcessId())
	if err == nil {
		n.pipe, err = pipeServer(s)
	}
	if err == nil {
		n.proven = false
		var launched bool
		var launchErr error
		n.process, launched, launchErr = shellElevation(source.path, s.argument()+" --fixture-uac-child")
		if !launched && n.process == 0 {
			n.proven = true
			err = ErrElevation
		} else if n.process == 0 {
			a.Hold = true
			err = ErrElevation
		} else {
			result.Accepted = true
			pid, pidErr := windows.GetProcessId(n.process)
			err = launchErr
			if err == nil {
				err = pidErr
			}
			if err == nil {
				err = parentProtocol(context.Background(), a, n, pid, fixturePeer)
			}
			result.KernelPeersAndOriginalFile = err == nil
			if err != nil && n.pipe != 0 {
				if windows.CloseHandle(n.pipe) != nil {
					a.Hold = true
				}
				n.pipe = 0
			}
			status, waitErr := windows.WaitForSingleObject(n.process, 150000)
			if waitErr != nil || status != windows.WAIT_OBJECT_0 {
				a.Hold = true
			} else {
				var code uint32
				if windows.GetExitCodeProcess(n.process, &code) != nil || code != 0 {
					err = ErrElevation
				}
				if n.job != 0 {
					if waitScopeEmpty(n.job) != nil {
						a.Hold = true
					}
				}
				if !a.Hold {
					n.proven = true
					result.OriginalRootAndTreeExited = true
				}
			}
		}
	}
	if !a.Hold {
		if a.Close() != nil {
			a.Hold = true
		} else {
			result.CustodyClosed = true
		}
	}
	result.Hold = a.Hold
	if saveFixtureNew(filepath.Join(root, "uac-fixture-result.json"), result) != nil {
		a.Preserve()
	}
	if a.Hold {
		for {
			time.Sleep(time.Hour)
			runtime.KeepAlive(a)
		}
	}
	if err != nil || !result.KernelPeersAndOriginalFile || !result.OriginalRootAndTreeExited {
		return 88
	}
	return 0
}
