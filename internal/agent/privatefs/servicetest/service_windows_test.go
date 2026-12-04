//go:build windows

// Package servicetest runs the real SCM virtual-account regression, not an
// impersonated administrator. Opt-in avoids mutating SCM during ordinary tests.
package servicetest

import (
	"context"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const serviceName = "CRMFAgentTest"

func TestMain(m *testing.M) {
	if len(os.Args) == 4 && os.Args[1] == "--privatefs-selftest" {
		root := os.Args[3]
		switch os.Args[2] {
		case "prepare":
			os.Exit(prepare(root))
		case "service":
			if e := svc.Run(serviceName, &selftest{root}); e != nil {
				os.Exit(90)
			}
			os.Exit(0)
		case "verify":
			os.Exit(verify(root))
		}
		os.Exit(91)
	}
	os.Exit(m.Run())
}
func prepare(root string) int {
	s, e := spool.Create(context.Background(), filepath.Join(root, "spool"), 4)
	if e != nil {
		fmt.Println(e)
		return 1
	}
	if s.Close() != nil {
		return 2
	}
	if !ownedBy(filepath.Join(root, "spool", "state.db"), "S-1-5-32-544") {
		return 6
	}
	l, e := runlog.Open(filepath.Join(root, "logs"), runlog.Agent)
	if e != nil {
		fmt.Println(e)
		return 3
	}
	if l.Close() != nil {
		return 4
	}
	return 0
}

type selftest struct{ root string }

func (h *selftest) Execute(_ []string, _ <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending, WaitHint: 30000}
	// Assert the actual token user, not merely membership in a service SID group.
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil || user.User.Sid.String() != testSID() {
		return true, 10
	}
	status <- svc.Status{State: svc.Running}
	// Let the parent retain a process handle before this short-lived service
	// can report Stopped. SCM Stopped alone does not mean the EXE is unmapped.
	deadline := time.Now().Add(30 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(h.root, "release")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			return true, 20
		}
		time.Sleep(10 * time.Millisecond)
	}
	ctx := context.Background()
	s, e := spool.Open(ctx, filepath.Join(h.root, "spool"), 4)
	if e != nil {
		return true, 11
	}
	defer s.Close()
	lot, e := s.Begin(ctx, "2026-04-01")
	if e != nil {
		return true, 12
	}
	store, sale := "4", "synthetic"
	if lot.Append(ctx, []spool.Row{spool.FromCells([12]*string{&store, &sale})}) != nil {
		return true, 13
	}
	r, e := lot.Seal(ctx)
	if e != nil || r.Rows != 1 {
		return true, 14
	}
	file := filepath.Join(h.root, "spool", r.ID+".parquet")
	if privatefs.Check(file) != nil || !ownedBy(file, testSID()) {
		return true, 19
	}
	l, e := runlog.Open(filepath.Join(h.root, "logs"), runlog.Agent)
	if e != nil {
		return true, 15
	}
	if e = l.Write(runlog.Ready); e != nil {
		_ = l.Close()
		return true, 16
	}
	if l.Close() != nil {
		return true, 17
	}
	if s.Close() != nil {
		return true, 18
	}
	return false, 0
}
func ownedBy(path, expected string) bool {
	sd, e := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if e != nil {
		return false
	}
	owner, _, e := sd.Owner()
	if e != nil || owner.String() != expected {
		return false
	}
	acl, _, e := sd.DACL()
	if e != nil || acl == nil || acl.AceCount != 3 {
		return false
	}
	control, _, e := sd.Control()
	return e == nil && control&windows.SE_DACL_PROTECTED != 0
}
func verify(root string) int {
	ctx := context.Background()
	s, e := spool.Open(ctx, filepath.Join(root, "spool"), 4)
	if e != nil {
		return 1
	}
	defer s.Close()
	report, e := s.Inspect(ctx)
	if e != nil || len(report.Lots) != 2 {
		return 2
	}
	for _, lot := range report.Lots {
		if lot.State != "ready" || lot.Receipt.Rows != 1 {
			return 3
		}
		if _, _, e = s.ReadReady(ctx, lot.ID); e != nil {
			return 4
		}
	}
	entries, e := os.ReadDir(filepath.Join(root, "logs"))
	if e != nil || len(entries) != 2 {
		return 5
	}
	return 0
}
func testSID() string {
	data := utf16.Encode([]rune(strings.ToUpper(serviceName)))
	b := make([]byte, 2*len(data))
	for i, v := range data {
		binary.LittleEndian.PutUint16(b[2*i:], v)
	}
	sum := sha1.Sum(b)
	sid := "S-1-5-80"
	for i := 0; i < 5; i++ {
		sid += fmt.Sprintf("-%d", binary.LittleEndian.Uint32(sum[i*4:]))
	}
	return sid
}
func TestVirtualServicePrivateFiles(t *testing.T) {
	if os.Getenv("CRMF_SERVICE_INTEGRATION") != "1" {
		t.Skip("set CRMF_SERVICE_INTEGRATION=1 in an elevated Windows terminal")
	}
	admin, e := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if e != nil {
		t.Fatal(e)
	}
	member, e := windows.Token(0).IsMember(admin)
	if e != nil || !member {
		t.Fatal("requires elevated Windows administrator; no administrator-token substitute for service")
	}
	// Never touches ProgramData or an installed CRMFAgent service. Own nonce only.
	programFiles, e := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join(programFiles, "CRMF-privatefs-test-"+uuid.NewString())
	sd, e := windows.SecurityDescriptorFromString("O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + testSID() + ")")
	if e != nil {
		t.Fatal(e)
	}
	name, e := windows.UTF16PtrFromString(root)
	if e != nil {
		t.Fatal(e)
	}
	attr := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	if e = windows.CreateDirectory(name, &attr); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := os.RemoveAll(root); e != nil {
			t.Error(e)
		}
	}()
	exe := filepath.Join(root, "selftest.exe")
	cmd := exec.Command("go", "test", "-c", "-o", exe, "-ldflags=-X github.com/crmf/crmf/internal/agent/privatefs.agentServiceSID="+testSID(), ".")
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("build: %v %s", e, out)
	}
	run := func(mode string) {
		t.Helper()
		if out, e := exec.Command(exe, "--privatefs-selftest", mode, root).CombinedOutput(); e != nil {
			t.Fatalf("%s: %v %s", mode, e, out)
		}
	}
	run("prepare")
	manager, e := mgr.Connect()
	if e != nil {
		t.Fatal(e)
	}
	defer manager.Disconnect()
	service, e := manager.CreateService(serviceName, exe, mgr.Config{StartType: mgr.StartManual, ServiceStartName: `NT SERVICE\CRMFAgentTest`}, "--privatefs-selftest", "service", root)
	if e != nil {
		t.Fatal(e)
	}
	var process windows.Handle
	waitProcess := func() {
		if process != 0 {
			result, err := windows.WaitForSingleObject(process, 30000)
			if err != nil || result != windows.WAIT_OBJECT_0 {
				t.Errorf("service process did not exit: %d %v", result, err)
			}
			_ = windows.CloseHandle(process)
			process = 0
		}
	}
	defer func() {
		_, _ = service.Control(svc.Stop)
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			s, e := service.Query()
			if e == nil && s.State == svc.Stopped {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		waitProcess()
		if e := service.Delete(); e != nil {
			t.Error(e)
		}
		_ = service.Close()
	}()
	for cycle := 0; cycle < 2; cycle++ {
		_ = os.Remove(filepath.Join(root, "release"))
		if e = service.Start(); e != nil {
			t.Fatal(e)
		}
		deadline := time.Now().Add(30 * time.Second)
		for {
			s, e := service.Query()
			if e != nil {
				t.Fatal(e)
			}
			if process == 0 && s.ProcessId != 0 {
				process, e = windows.OpenProcess(windows.SYNCHRONIZE, false, s.ProcessId)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(filepath.Join(root, "release"), nil, 0600); e != nil {
					t.Fatal(e)
				}
			}
			if s.State == svc.Stopped {
				waitProcess()
				if s.Win32ExitCode != 0 || s.ServiceSpecificExitCode != 0 {
					t.Fatalf("real service failed: win32=%d step=%d", s.Win32ExitCode, s.ServiceSpecificExitCode)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("service timed out")
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	run("verify")
}
