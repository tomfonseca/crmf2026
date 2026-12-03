//go:build windows

package setupstage

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// Uses the REAL native environment composer and managed KnownFolder code in a
// non-elevated, read-only child. No installer admission, state, ACL writes or UAC.
func TestClosedEnvironmentSupportsManagedKnownFolders(t *testing.T) {
	win, err := windows.GetWindowsDirectory()
	if err != nil {
		t.Fatal(err)
	}
	framework := "Framework64"
	platform := "x64"
	if runtime.GOARCH == "386" {
		framework = "Framework"
		platform = "x86"
	}
	_, source, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(source) {
		t.Fatal("read-only managed fixture requires original source checkout")
	}
	repo := filepath.Clean(filepath.Join(filepath.Dir(source), "..", ".."))
	root := t.TempDir()
	image := filepath.Join(root, "folder-fixture.exe")
	compile := exec.Command(filepath.Join(win, "Microsoft.NET", framework, "v4.0.30319", "csc.exe"), "/nologo", "/warnaserror+", "/target:exe", "/platform:"+platform, "/out:"+image, "/win32manifest:"+filepath.Join(repo, "installer", "preview-wpf", "preview.manifest"), filepath.Join(repo, "installer", "application", "JourneyPackagePlan.cs"), filepath.Join(repo, "tests", "fixtures", "installer-known-folders", "Fixture.cs"))
	if out, e := compile.CombinedOutput(); e != nil {
		t.Fatalf("compile read-only managed fixture: %v %s", e, out)
	}
	block, err := environment(win, root)
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(image)
	child.Dir = root
	child.Env = strings.Split(strings.TrimSuffix(string(utf16.Decode(block)), "\x00\x00"), "\x00")
	out, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("actual closed loader environment rejects managed KnownFolder: %v %s", err, out)
	}
	lines := strings.FieldsFunc(string(out), func(r rune) bool { return r == '\r' || r == '\n' })
	if len(lines) != 2 {
		t.Fatal("missing known folder observations")
	}
	for i, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramData, windows.FOLDERID_ProgramFiles} {
		expected, e := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT_PATH)
		if e != nil || lines[i] != expected {
			t.Fatal("closed environment changed OS destination", e)
		}
	}
}
