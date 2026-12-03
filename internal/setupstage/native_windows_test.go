//go:build windows

package setupstage

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// These tests parse synthetic descriptors only. No SetSecurityInfo/CreateDirectory,
// nativeFactory, native start, installed paths, token changes or elevation.
func TestPrivateDescriptorPolicy(t *testing.T) {
	cases := []struct {
		name, descriptor string
		valid            bool
	}{
		{"directory", directorySD, true}, {"file", fileSD, true},
		{"system-owner", "O:SYD:P(A;;FA;;;SY)(A;;FA;;;BA)", true},
		{"unprotected", "O:BAD:(A;;FA;;;SY)(A;;FA;;;BA)", false},
		{"owner-user", "O:S-1-5-21-1-2-3-1001D:P(A;;FA;;;SY)(A;;FA;;;BA)", false},
		{"extra-user", "O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FR;;;BU)", false},
		{"empty", "O:BAD:P", false},
		{"null", "O:BAD:NO_ACCESS_CONTROL", false},
		{"duplicate-admin", "O:BAD:P(A;;FA;;;BA)(A;;FA;;;BA)", false},
		{"weak-grant", "O:BAD:P(A;;FR;;;SY)(A;;FA;;;BA)", false},
		{"inherit-only", "O:BAD:P(A;IO;FA;;;SY)(A;;FA;;;BA)", false},
		{"deny", "O:BAD:P(D;;FA;;;SY)(A;;FA;;;BA)", false},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			sd, err := windows.SecurityDescriptorFromString(item.descriptor)
			if err != nil {
				t.Fatal("synthetic descriptor", err)
			}
			if trustedDescriptor(sd, true) != item.valid {
				t.Fatal("policy mismatch")
			}
		})
	}
	if trustedDescriptor(nil, true) {
		t.Fatal("nil descriptor accepted")
	}
}

func TestAncestorDoesNotGrantUntrustedReplacement(t *testing.T) {
	for _, right := range []uint32{windows.DELETE, windows.WRITE_DAC, windows.WRITE_OWNER, windows.FILE_WRITE_DATA, windows.FILE_WRITE_EA, windows.FILE_WRITE_ATTRIBUTES, windows.GENERIC_WRITE, windows.GENERIC_ALL, 0x40, windows.FILE_READ_DATA, 0x4 /* FILE_ADD_SUBDIRECTORY */, windows.READ_CONTROL} {
		t.Run(fmt.Sprintf("%x", right), func(t *testing.T) {
			text := fmt.Sprintf("O:SYD:(A;;FA;;;SY)(A;;FA;;;BA)(A;;0x%x;;;BU)", right)
			sd, err := windows.SecurityDescriptorFromString(text)
			if err != nil {
				t.Fatal(err)
			}
			allowed := right == windows.FILE_READ_DATA || right == 0x4 /* FILE_ADD_SUBDIRECTORY */ || right == windows.READ_CONTROL
			if trustedDescriptor(sd, false) != allowed {
				t.Fatal("ancestor replacement gate mismatch")
			}
		})
	}
}

func TestLocalPathSyntaxBeforeAnyFilesystemAPI(t *testing.T) {
	for _, path := range []string{`C:\`, `C:\ProgramData`, `C:\Pasta com espaços\área`} {
		if !canonicalLocal(path) {
			t.Fatal("canonical rejected", path)
		}
	}
	for _, path := range []string{"", `relative`, `C:relative`, `C:/ProgramData`, `\\server\share`, `\\?\C:\path`, `C:\one\..\two`, `C:\one:stream`, `C:\end.`, `C:\end `, `C:\NUL`, `C:\aux.txt`, `C:\COM1`, `C:\LPT9.txt`, `C:\bad?`, `C:\bad"`, "C:\\bad\n", `C:\` + strings.Repeat("a", 240)} {
		if canonicalLocal(path) {
			t.Fatal("unsafe path accepted", path)
		}
	}
}

func TestEnvironmentIsExplicitAndDoubleTerminated(t *testing.T) {
	t.Setenv("SystemDrive", "Z:") // not inherited, just like proxy/CLR state
	t.Setenv("HTTP_PROXY", "http://public-fixture.invalid")
	block, err := environment(`C:\Windows`, `C:\ProgramData\CRMF-Loader-Stage-synthetic\temp`)
	if err != nil || len(block) < 2 || block[len(block)-1] != 0 || block[len(block)-2] != 0 {
		t.Fatal("invalid environment block")
	}
	rows := strings.Split(strings.TrimSuffix(string(utf16.Decode(block)), "\x00\x00"), "\x00")
	if len(rows) != 6 {
		t.Fatal("environment not closed", rows)
	}
	if !strings.Contains("\x00"+strings.Join(rows, "\x00")+"\x00", "\x00SystemDrive=C:\x00") {
		t.Fatal("OS-derived SystemDrive missing")
	}
	for i, row := range rows {
		if i > 0 && strings.ToUpper(rows[i-1]) >= strings.ToUpper(row) {
			t.Fatal("environment not sorted")
		}
		if strings.Contains(row, "APPDOMAIN") || strings.Contains(row, "COMPLUS") || strings.Contains(row, "PASSWORD") || strings.Contains(row, "HTTP_PROXY") {
			t.Fatal("ambient state inherited")
		}
	}
	if _, err := environment(`\\host\windows`, `C:\temp`); err == nil {
		t.Fatal("UNC environment admitted")
	}
	if _, err := environment(`C:\Windows`, "C:\\temp\x00secret"); err == nil {
		t.Fatal("NUL environment admitted")
	}
}
