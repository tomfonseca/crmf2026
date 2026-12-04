package privatefs

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"
)

func TestDiagnosticPreservesCodeAndSentinelsWithoutPaths(t *testing.T) {
	native := fmt.Errorf("secret-path/erp: %w", syscall.Errno(1307))
	e := Diagnose("spool_criar_lote", ErrPrivate, Diagnose("privatefs_criar_arquivo", ErrPrivate, native))
	if !errors.Is(e, ErrPrivate) || !errors.Is(e, syscall.Errno(1307)) {
		t.Fatal("lost error identity")
	}
	detail := Detail(e)
	if strings.Contains(e.Error(), "secret") || strings.Contains(detail, "secret") || !strings.Contains(detail, "privatefs_criar_arquivo win32=1307") {
		t.Fatal(detail)
	}
	if Detail(native) != "" {
		t.Fatal("raw native error escaped")
	}
	if !errors.Is(Diagnose("privatefs_dacl", ErrPrivate, nil), ErrPrivate) {
		t.Fatal("policy sentinel")
	}
}
