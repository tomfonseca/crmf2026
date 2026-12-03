package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
)

func TestSpoolCLIRequiresNoSourceOrPassword(t *testing.T) {
	for _, command := range []string{"spool-inspect", "spool-abandon"} {
		var out, errOut bytes.Buffer
		calls := 0
		deps := dependencies{config: func(string) (source.Config, error) { t.Fatal("source config touched"); return source.Config{}, nil }, password: func() ([]byte, error) { t.Fatal("password requested"); return nil, nil }, inspect: func(_ context.Context, root string, store int32) (spool.Inspection, error) {
			calls++
			if root != "fixture" || store != 4 {
				t.Fatal("wrong scope")
			}
			return spool.Inspection{LocalOnly: true, Lots: []spool.LotInspection{}}, nil
		}, abandon: func(_ context.Context, root string, store int32, id, digest string) (spool.Abandonment, error) {
			calls++
			if root != "fixture" || store != 4 || id != strings.Repeat("a", 32) || digest != strings.Repeat("b", 64) {
				t.Fatal("wrong explicit target")
			}
			return spool.Abandonment{State: "abandoned", LocalOnly: true}, nil
		}}
		args := []string{command, "--spool", "fixture", "--source-store", "4"}
		if command == "spool-abandon" {
			args = append(args, "--local-id", strings.Repeat("a", 32), "--inspection-sha256", strings.Repeat("b", 64), "--confirm-preserve")
		}
		if code := run(t.Context(), args, &out, &errOut, deps); code != 0 || calls != 1 || !strings.Contains(out.String(), `"local_only":true`) {
			t.Fatal("offline inspection/abandonment failed")
		}
	}
}
func TestSpoolCLIRejectsMissingConfirmationAndSecretFlags(t *testing.T) {
	for _, args := range [][]string{
		{"spool-abandon", "--spool", "fixture", "--source-store", "4", "--local-id", strings.Repeat("a", 32), "--inspection-sha256", strings.Repeat("b", 64)},
		{"spool-inspect", "--spool", "fixture", "--source-store", "2147483648"},
		{"spool-inspect", "--password", "DO_NOT_ECHO"},
		{"spool-abandon", "--password", "DO_NOT_ECHO"},
		{"capture-local", "--config", "fixture", "--day", "2026-04-01", "--spool-new", "new", "--spool-existing", "existing"},
	} {
		var out, errOut bytes.Buffer
		if run(t.Context(), args, &out, &errOut, dependencies{}) != 2 || strings.Contains(out.String()+errOut.String(), "DO_NOT_ECHO") {
			t.Fatal("unsafe command accepted or echoed")
		}
	}
}
func TestSpoolCLIRedactsAndReturnsZeroOutputOnError(t *testing.T) {
	var out, errOut bytes.Buffer
	deps := dependencies{inspect: func(context.Context, string, int32) (spool.Inspection, error) {
		return spool.Inspection{}, errors.New("PRIVATE_SECRET_DRIVER_PATH")
	}}
	if run(t.Context(), []string{"spool-inspect", "--spool", "fixture", "--source-store", "4"}, &out, &errOut, deps) != 1 || out.Len() != 0 || strings.Contains(errOut.String(), "PRIVATE_SECRET_DRIVER_PATH") {
		t.Fatal("unsafe inspection error")
	}
}
func TestCaptureExistingIsExplicitAndClearsPassword(t *testing.T) {
	pw := []byte("SYNTHETIC_SECRET")
	var out, errOut bytes.Buffer
	called := false
	deps := dependencies{config: func(string) (source.Config, error) { return source.Config{}, nil }, password: func() ([]byte, error) { return pw, nil }, captureExisting: func(_ context.Context, _ source.Config, _ []byte, day, root string) (spool.Receipt, error) {
		called = true
		if day != "2026-04-01" || root != "existing" {
			t.Fatal("scope lost")
		}
		return spool.Receipt{LocalOnly: true}, nil
	}}
	if run(t.Context(), []string{"capture-local", "--config", "unused", "--day", "2026-04-01", "--spool-existing", "existing"}, &out, &errOut, deps) != 0 || !called || bytes.Count(pw, []byte{0}) != len(pw) {
		t.Fatal("existing capture dispatch or password lifetime")
	}
}
