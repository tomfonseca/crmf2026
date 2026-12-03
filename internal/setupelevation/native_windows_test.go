//go:build windows

package setupelevation

import (
	"context"
	"encoding/json"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// Test-only peer verifier intentionally omits publisher. It is used ONLY by
// synthetic Go-to-Go pipe fixtures; production calls always use peerFacts.
func fixturePeer(_ context.Context, pid uint32) (facts, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return facts{}, err
	}
	var b [512]uint16
	size := uint32(len(b))
	err = windows.QueryFullProcessImageName(h, 0, &b[0], &size)
	ce := windows.CloseHandle(h)
	if err != nil || ce != nil {
		return facts{}, ErrElevation
	}
	s, err := openSource(windows.UTF16ToString(b[:size]))
	if err != nil {
		return facts{}, err
	}
	f, err := s.facts()
	if s.close() != nil {
		return facts{}, ErrElevation
	}
	return f, err
}
func fixtureSource() (*Source, error) {
	path, file, err := openSelf()
	if err != nil {
		return nil, err
	}
	f, err := file.facts()
	if err != nil {
		file.close()
		return nil, err
	}
	return &Source{&sourceState{file: file, path: path, original: f}}, nil
}
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--fixture-uac-parent" {
		os.Exit(manualUACParent())
	}
	if len(os.Args) == 3 && os.Args[2] == "--fixture-uac-child" {
		s, err := parseSession(os.Args[1])
		if err != nil {
			os.Exit(80)
		}
		os.Exit(manualUACChild(s))
	}
	if len(os.Args) == 2 && os.Args[1] == "--scope-leaf" {
		for i := 0; i < 400; i++ {
			if _, err := os.Stat("release-nested"); err == nil {
				os.Exit(0)
			}
			time.Sleep(25 * time.Millisecond)
		}
		os.Exit(74)
	}
	if len(os.Args) == 2 {
		if s, err := parseSession(os.Args[1]); err == nil {
			os.Exit(fixtureChild(s))
		}
	}
	os.Exit(m.Run())
}
func fixtureChild(s session) int {
	source, err := fixtureSource()
	if err != nil {
		return 70
	}
	n := &nativeCustody{proven: true}
	a := &Admission{admissionState: &admissionState{source: source, native: n}}
	if childProtocol(context.Background(), a, n, s, fixturePeer) != nil {
		a.Close()
		return 71
	}
	// Marker represents synthetic callback, NOT installation. It can occur ONLY
	// after exact file/PID peer, original job membership and parent ACK succeeded.
	if os.WriteFile("synthetic-effect", []byte("public synthetic callback"), 0600) != nil {
		return 72
	}
	if _, err := os.Stat("fixture-nested"); err == nil {
		if fixtureNested() != nil {
			return 75
		}
	}
	if a.Close() != nil {
		return 73
	}
	return 0
}
func fixtureNested() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	app, _ := windows.UTF16PtrFromString(self)
	cmd, _ := windows.UTF16FromString(windows.ComposeCommandLine([]string{self, "--scope-leaf"}))
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attrs.Delete()
	jobs := [1]windows.Handle{job}
	var pin runtime.Pinner
	pin.Pin(&jobs[0])
	defer pin.Unpin()
	if attrs.Update(0x2000d, unsafe.Pointer(&jobs[0]), unsafe.Sizeof(jobs)) != nil {
		return ErrElevation
	}
	s := windows.StartupInfoEx{StartupInfo: windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfoEx{}))}, ProcThreadAttributeList: attrs.List()}
	var p windows.ProcessInformation
	if windows.CreateProcess(app, &cmd[0], nil, nil, false, windows.CREATE_NO_WINDOW|windows.EXTENDED_STARTUPINFO_PRESENT, nil, nil, &s.StartupInfo, &p) != nil {
		return ErrElevation
	}
	if windows.CloseHandle(p.Thread) != nil || windows.CloseHandle(p.Process) != nil {
		return ErrElevation
	}
	return nil
}

func fixtureLaunch(t *testing.T, s session, dir string) windows.Handle {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	app, _ := windows.UTF16PtrFromString(self)
	cmd, _ := windows.UTF16FromString(windows.ComposeCommandLine([]string{self, s.argument()}))
	cwd, _ := windows.UTF16PtrFromString(dir)
	windir, err := windows.GetWindowsDirectory()
	if err != nil {
		t.Fatal(err)
	}
	env, _ := windows.UTF16FromString("SystemRoot=" + windir)
	env = append(env, 0)
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var p windows.ProcessInformation
	if windows.CreateProcess(app, &cmd[0], nil, nil, false, windows.CREATE_NO_WINDOW|windows.CREATE_UNICODE_ENVIRONMENT, &env[0], cwd, &startup, &p) != nil {
		t.Fatal("fixture process")
	}
	if windows.CloseHandle(p.Thread) != nil {
		t.Fatal("fixture thread close unknown; no kill")
	}
	return p.Process
}
func TestNativeOriginalSourceGuards(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "original")
	if os.Mkdir(dir, 0700) != nil {
		t.Fatal("dir")
	}
	path := filepath.Join(dir, "source.exe")
	if os.WriteFile(path, []byte("synthetic file NOT signed executable"), 0600) != nil {
		t.Fatal("file")
	}
	source, err := openSource(path)
	if err != nil {
		t.Fatal("original personal source guards", err)
	}
	before, err := source.facts()
	if err != nil {
		t.Fatal(err)
	}
	if file, err := os.OpenFile(path, os.O_WRONLY, 0600); err == nil {
		file.Close()
		t.Fatal("original writable while pinned")
	}
	if os.Rename(dir, dir+"-retarget") == nil {
		t.Fatal("parent retarget allowed")
	}
	after, err := source.facts()
	if err != nil || !before.matches(after) || source.close() != nil || source.close() != nil {
		t.Fatal("source changed or sticky clean close")
	}
	if _, err := source.facts(); err != ErrElevation {
		t.Fatal("closed source revived")
	}
	if os.Rename(dir, dir+"-released") != nil {
		t.Fatal("guards not released")
	}
	for _, p := range []string{`\\server\share\setup.exe`, `C:\a\..\setup.exe`, `C:\a\setup.exe:stream`, `C:\a.\setup.exe`, "C:\\a\\bad\n.exe", "relative.exe"} {
		if sourcePath(p) {
			t.Fatal("bad source path", p)
		}
	}
}
func TestNativeUACProtocolWithoutElevationOrPublisherAdmission(t *testing.T) {
	for _, negative := range []bool{false, true} {
		t.Run(map[bool]string{false: "exact_original", true: "wrong_kernel_peer"}[negative], func(t *testing.T) {
			dir := t.TempDir()
			if !negative {
				if os.WriteFile(filepath.Join(dir, "fixture-nested"), []byte("public nested fixture"), 0600) != nil {
					t.Fatal("case")
				}
				defer os.WriteFile(filepath.Join(dir, "release-nested"), []byte("public release"), 0600)
			}
			source, err := fixtureSource()
			if err != nil {
				t.Fatal(err)
			}
			defer source.Close()
			s, err := newSession(windows.GetCurrentProcessId())
			if err != nil {
				t.Fatal(err)
			}
			pipe, err := pipeServer(s)
			if err != nil {
				t.Fatal("private local pipe", err)
			}
			n := &nativeCustody{pipe: pipe}
			a := &Admission{admissionState: &admissionState{source: source, native: n}}
			n.process = fixtureLaunch(t, s, dir)
			pid, err := windows.GetProcessId(n.process)
			if err != nil {
				t.Fatal(err)
			}
			want := pid
			if negative {
				want++
			}
			err = parentProtocol(context.Background(), a, n, want, fixturePeer)
			if negative {
				if err != ErrElevation {
					t.Fatal("foreign PID admitted")
				}
				if windows.CloseHandle(n.pipe) != nil {
					t.Fatal("pipe close")
				}
				n.pipe = 0
			} else if err != nil {
				t.Fatal("native protocol", err)
			}
			status, err := windows.WaitForSingleObject(n.process, 15000)
			if err != nil || status != windows.WAIT_OBJECT_0 {
				t.Fatal("original child exit unconfirmed, no kill/relaunch")
			}
			var code uint32
			if windows.GetExitCodeProcess(n.process, &code) != nil {
				t.Fatal("exit")
			}
			_, markerErr := os.Stat(filepath.Join(dir, "synthetic-effect"))
			if negative {
				if code == 0 || markerErr == nil {
					t.Fatal("callback ran without original kernel peer")
				}
			} else {
				active, scopeErr := scopeActive(n.job)
				if scopeErr != nil || active == 0 {
					t.Fatal("outer original group lost nested JOB_LIST descendant after root exited")
				}
				if os.WriteFile(filepath.Join(dir, "release-nested"), []byte("public release"), 0600) != nil {
					t.Fatal("release")
				}
				if code != 0 || markerErr != nil || waitScopeEmpty(n.job) != nil {
					t.Fatal("callback/group not confirmed")
				}
			}
			n.proven = true
			if a.Close() != nil {
				t.Fatal("custody close")
			}
		})
	}
}
func TestNativeResumeCoordinatorExplicitRequestAndBusy(t *testing.T) {
	for _, paused := range []bool{true, false} {
		t.Run(map[bool]string{true: "paused_original_only", false: "active_UI_not_relaunched"}[paused], func(t *testing.T) {
			source, err := fixtureSource()
			if err != nil {
				t.Fatal(err)
			}
			defer source.Close()
			s, err := newSession(windows.GetCurrentProcessId())
			if err != nil {
				t.Fatal(err)
			}
			h, err := pipeServer(s)
			if err != nil {
				t.Fatal(err)
			}
			// PERSONAL fixture server, not machine BA/SYSTEM admission or UAC.
			c := startCoordinator(context.Background(), h, source, fixturePeer)
			done := make(chan error, 1)
			if paused {
				go func() { done <- c.WaitResume(context.Background()) }()
				deadline := time.Now().Add(5 * time.Second)
				for {
					c.mu.Lock()
					ready := c.paused
					c.mu.Unlock()
					if ready {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("pause not published")
					}
					time.Sleep(time.Millisecond)
				}
			}
			client, err := pipeClient(s)
			if err != nil {
				t.Fatal(err)
			}
			forwarded, err := forwardOriginal(context.Background(), client, source, fixturePeer)
			if windows.CloseHandle(client) != nil {
				t.Fatal("client close")
			}
			if !forwarded || (paused && err != nil) || (!paused && err != ErrAlreadyRunning) {
				t.Fatal("wrong coordinator decision", err)
			}
			if paused {
				select {
				case err := <-done:
					if err != nil {
						t.Fatal(err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("original not signaled")
				}
			} else {
				select {
				case <-c.requests:
					t.Fatal("active UI resumed again")
				default:
				}
			}
			if c.Close() != nil || c.Close() != nil {
				t.Fatal("coordinator close")
			}
		})
	}
}

func TestNativeABIsAndUnknownScope(t *testing.T) {
	if Requirements() != nil {
		t.Fatal("this fixture machine lacks declared Windows/.NET prerequisite")
	}
	want := uintptr(112)
	if runtime.GOARCH == "386" {
		want = 60
	}
	if unsafe.Sizeof(shellInfo{}) != want || unsafe.Sizeof(scopeAccounting{}) != 48 {
		t.Fatal("SDK ABI")
	}
	if scopePolicy(windows.InvalidHandle) != ErrElevation || scopeContainsOnly(windows.InvalidHandle, 1) != ErrElevation {
		t.Fatal("unknown native scope accepted")
	}
	if _, err := scopeActive(windows.InvalidHandle); err != ErrElevation {
		t.Fatal("unknown count accepted")
	}
	if b, err := json.Marshal(publicFacts()); err != nil || len(b) == 0 {
		t.Fatal("fixture public facts")
	}
}
