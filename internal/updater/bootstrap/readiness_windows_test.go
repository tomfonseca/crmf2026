//go:build windows

package bootstrap

import (
	"context"
	"os"
	"testing"

	"github.com/crmf/crmf/internal/agent/managed"
	"golang.org/x/sys/windows"
)

func TestNativeProcessProofReadsOnlyOwnProcessAndRejectsWrongAccountOrImage(t *testing.T) {
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		t.Fatal(e)
	}
	executable, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	pid := uint32(os.Getpid())
	stamp, e := nativeProcessAccount(context.Background(), pid, executable, user.User.Sid)
	if e != nil {
		t.Fatal("own process/token query", e)
	}
	expected, e := managed.ProcessStamp(pid)
	if e != nil || stamp != expected {
		t.Fatal("process lifetime not bound")
	}
	other, e := windows.CreateWellKnownSid(windows.WinNullSid)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = nativeProcessAccount(context.Background(), pid, executable, other); e == nil {
		t.Fatal("wrong actual account accepted")
	}
	if _, e = nativeProcessAccount(context.Background(), pid, executable+"-different", user.User.Sid); e == nil {
		t.Fatal("wrong selected image accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = nativeProcessAccount(ctx, pid, executable, user.User.Sid); e == nil {
		t.Fatal("cancelled query accepted")
	}
	// This is NOT NT SERVICE acceptance; no product process, service or vault read.
}
