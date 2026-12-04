//go:build windows

package privatefs

import (
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Same message module as the MSI; FormatMessage is the Event Viewer rendering
// API. No registry write, service registration or ERP path is needed.
func TestEventCreateRendersAllAgentEventIDs(t *testing.T) {
	system, e := windows.GetSystemDirectory()
	if e != nil {
		t.Fatal(e)
	}
	module, e := windows.LoadLibraryEx(filepath.Join(system, "EventCreate.exe"), 0, windows.LOAD_LIBRARY_AS_DATAFILE|windows.LOAD_LIBRARY_AS_IMAGE_RESOURCE)
	if e != nil {
		t.Fatal(e)
	}
	defer windows.FreeLibrary(module)
	message, e := windows.UTF16PtrFromString("etapa spool_criar_lote win32=1307")
	if e != nil {
		t.Fatal(e)
	}
	args := [1]*uint16{message}
	for _, id := range []uint32{1, 10, 11, 13, 14, 15, 16, 17, 100, 101, 102, 103, 104} {
		buf := make([]uint16, 2048)
		// #nosec G103 -- FormatMessage ARGUMENT_ARRAY expects native pointers to UTF16 strings.
		_, e = windows.FormatMessage(windows.FORMAT_MESSAGE_FROM_HMODULE|windows.FORMAT_MESSAGE_ARGUMENT_ARRAY, uintptr(module), id, 0, buf, (*byte)(unsafe.Pointer(&args[0])))
		if e != nil {
			t.Fatalf("id=%d: %v", id, e)
		}
		if !strings.Contains(windows.UTF16ToString(buf), "etapa spool_criar_lote win32=1307") {
			t.Fatalf("id=%d lost insertion", id)
		}
	}
}
