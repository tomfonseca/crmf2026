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

func TestVersionAndHelpDoNotTouchDependencies(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"help"}, {"--help"}} {
		var out, err bytes.Buffer
		if run(t.Context(), args, &out, &err, dependencies{}) != 0 || out.Len() == 0 {
			t.Fatal("offline command failed")
		}
	}
}
func TestCLIRejectsSecretFlags(t *testing.T) {
	for _, command := range []string{"diagnose", "capture-local"} {
		var out, err bytes.Buffer
		if run(t.Context(), []string{command, "--password", "DO_NOT_ECHO"}, &out, &err, dependencies{}) != 2 || strings.Contains(out.String()+err.String(), "DO_NOT_ECHO") {
			t.Fatal("secret argument accepted or leaked")
		}
	}
}
func TestCaptureCLIIsLocalAndClearsPassword(t *testing.T) {
	for _, fail := range []bool{false, true} {
		pw := []byte("SYNTHETIC_SECRET")
		var out, errOut bytes.Buffer
		deps := dependencies{config: func(string) (source.Config, error) { return source.Config{}, nil }, password: func() ([]byte, error) { return pw, nil }, capture: func(_ context.Context, _ source.Config, p []byte, day, root string) (spool.Receipt, error) {
			if day != "2026-04-01" || root != "unused-new-folder" || string(p) != "SYNTHETIC_SECRET" {
				t.Fatal("capture binding lost")
			}
			if fail {
				return spool.Receipt{}, errors.New("SYNTHETIC_SECRET DSN")
			}
			return spool.Receipt{LocalOnly: true, Format: spool.Format, Rows: 201}, nil
		}}
		code := run(t.Context(), []string{"capture-local", "--config", "unused", "--day", "2026-04-01", "--spool-new", "unused-new-folder"}, &out, &errOut, deps)
		if (fail && (code != 1 || out.Len() != 0)) || (!fail && (code != 0 || !strings.Contains(out.String(), `"local_only":true`))) || bytes.Count(pw, []byte{0}) != len(pw) || strings.Contains(out.String()+errOut.String(), "SYNTHETIC_SECRET") {
			t.Fatal("unsafe capture CLI result or secret lifetime")
		}
	}
}
func TestDiagnosticClearsPasswordAndRedactsFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		pw := []byte("SYNTHETIC_SECRET")
		var captured []byte
		var out, errOut bytes.Buffer
		deps := dependencies{config: func(string) (source.Config, error) { return source.Config{}, nil }, password: func() ([]byte, error) { return pw, nil }, diagnose: func(_ context.Context, _ source.Config, p []byte) (source.Report, error) {
			captured = p
			if fail {
				return source.Report{}, errors.New("SYNTHETIC_SECRET DSN")
			}
			return source.Report{Scope: "connection_metadata_only", ReadOnly: true}, nil
		}}
		got := run(t.Context(), []string{"diagnose", "--config", "unused.json"}, &out, &errOut, deps)
		if (fail && got != 1) || (!fail && got != 0) || captured == nil || bytes.Count(pw, []byte{0}) != len(pw) || strings.Contains(out.String()+errOut.String(), "SYNTHETIC_SECRET") {
			t.Fatal("unsafe password lifetime/output")
		}
	}
}
func TestConfigAndPromptFailurePreventConnection(t *testing.T) {
	var out, errOut bytes.Buffer
	deps := dependencies{config: func(string) (source.Config, error) { return source.Config{}, source.ErrConfig }, password: func() ([]byte, error) { t.Fatal("prompt after bad config"); return nil, nil }}
	if run(t.Context(), []string{"diagnose", "--config", "missing"}, &out, &errOut, deps) != 2 {
		t.Fatal("config failure")
	}
	deps.config = func(string) (source.Config, error) { return source.Config{}, nil }
	pw := []byte("secret")
	deps.password = func() ([]byte, error) { return pw, errors.New("SECRET") }
	if run(t.Context(), []string{"diagnose", "--config", "unused"}, &out, &errOut, deps) != 2 || bytes.Count(pw, []byte{0}) != len(pw) {
		t.Fatal("prompt failure")
	}
}
