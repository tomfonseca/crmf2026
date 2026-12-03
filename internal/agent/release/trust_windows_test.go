//go:build windows

package release

import (
	"os"
	"testing"
)

func TestUnsignedNativeBinaryRefused(t *testing.T) {
	path, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	if Authenticode(path) == nil {
		t.Fatal("unsigned test artifact accepted")
	}
}
