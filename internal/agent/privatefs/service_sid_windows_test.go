//go:build windows

package privatefs

import (
	"golang.org/x/sys/windows"
	"runtime"
	"testing"
	"unsafe"
)

func TestStableAgentSIDMatchesNativeWindowsDerivation(t *testing.T) {
	name, e := windows.NewNTUnicodeString("CRMFAgent")
	if e != nil {
		t.Fatal(e)
	}
	var buffer [68]byte
	size := uint32(len(buffer))
	var pins runtime.Pinner
	pins.Pin(name)
	pins.Pin(name.Buffer)
	pins.Pin(&buffer[0])
	pins.Pin(&size)
	defer pins.Unpin()
	proc := windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlCreateServiceSid")
	if e = proc.Find(); e != nil {
		t.Fatal(e)
	}
	status, _, _ := proc.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)))
	if status != 0 || size > uint32(len(buffer)) {
		t.Fatal("native service SID derivation unconfirmed")
	}
	native := (*windows.SID)(unsafe.Pointer(&buffer[0]))
	fixed, e := fixedAgentSID()
	if e != nil || native.String() != agentServiceSID || !native.Equals(fixed) {
		t.Fatal("fixed catalog SID differs from Windows")
	}
}
func TestAgentDescriptorIncludesStableSIDBeforeServiceRegistration(t *testing.T) {
	sd, e := descriptorMode(true)
	if e != nil {
		t.Fatal(e)
	}
	acl, _, e := sd.DACL()
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil {
			t.Fatal("ACE unreadable")
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if sid.String() == "S-1-5-80-1248703148-1780780960-3361543044-3671829062-2267624773" {
			found = true
		}
	}
	if !found {
		t.Fatal("agent state would omit the virtual service SID before SCM registration")
	}
}
