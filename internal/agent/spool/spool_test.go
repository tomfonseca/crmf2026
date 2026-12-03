package spool

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"bytes"
	"github.com/parquet-go/parquet-go"
)

func ptr(s string) *string { return &s }
func row() Row {
	return FromCells([12]*string{ptr("4"), ptr("9"), ptr("10"), ptr("2026-04-01 10:00:00"), ptr("1"), ptr("12.30"), nil, ptr("8"), ptr("S"), nil, ptr("N"), ptr("-3")})
}
func TestRoundTripAndReopen(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	lot, e := s.Begin(ctx, "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	if e = lot.Append(ctx, []Row{row()}); e != nil {
		t.Fatal(e)
	}
	receipt, e := lot.Seal(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if receipt.Rows != 1 || !receipt.LocalOnly || receipt.Format != Format {
		t.Fatal("wrong receipt")
	}
	if _, e = lot.Seal(ctx); e == nil {
		t.Fatal("sealed twice")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	got, data, e := s.ReadReady(ctx, receipt.ID)
	if e != nil || got != receipt {
		t.Fatal("ready artifact mismatch", e)
	}
	values, e := parquet.Read[Row](bytes.NewReader(data), int64(len(data)))
	if e != nil || len(values) != 1 || !reflect.DeepEqual(values[0], row()) {
		t.Fatal("raw strings/null/unsupported state changed")
	}
	next, e := s.Begin(ctx, "2026-04-02")
	if e != nil || next.seq <= lot.seq || next.id == lot.id {
		t.Fatal("identity or local order reused")
	}
	_ = next.Stop()
}
func TestIncompleteAndTamperFailClosed(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	if other, e := Open(ctx, root, 4); e == nil {
		_ = other.Close()
		t.Fatal("concurrent process lease accepted")
	}
	lot, e := s.Begin(ctx, "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	if lot.Append(ctx, []Row{row()}) != nil || lot.Stop() != nil {
		t.Fatal("partial conservation")
	}
	if _, e = s.Begin(ctx, "2026-04-02"); e == nil {
		t.Fatal("continued incomplete capture")
	}
	if _, _, e = s.ReadReady(ctx, lot.id); e == nil {
		t.Fatal("adopted complete-looking unsealed file")
	}
	_ = s.Close()
	if other, e := Open(ctx, root, 7); e == nil {
		_ = other.Close()
		t.Fatal("source binding changed")
	}
	if os.Remove(filepath.Join(root, "state.db")) != nil {
		t.Fatal("test removal")
	}
	if other, e := Open(ctx, root, 4); e == nil {
		_ = other.Close()
		t.Fatal("missing state reset")
	}
}
func TestReadyRechecksBytes(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	lot, e := s.Begin(ctx, "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	_ = lot.Append(ctx, []Row{row()})
	r, e := lot.Seal(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if os.WriteFile(filepath.Join(root, r.ID+".parquet"), []byte("changed"), 0600) != nil {
		t.Fatal("tamper test")
	}
	if got, data, e := s.ReadReady(ctx, r.ID); e == nil || got != (Receipt{}) || data != nil {
		t.Fatal("corruption accepted")
	}
}
func TestLimitAndCancellationNotReady(t *testing.T) {
	for _, kind := range []string{"cancel", "long", "row_limit"} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			s, e := Create(ctx, filepath.Join(t.TempDir(), "spool"), 4)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			lot, e := s.Begin(ctx, "2026-04-01")
			if e != nil {
				t.Fatal(e)
			}
			defer lot.Stop()
			rows := []Row{row()}
			if kind == "cancel" {
				c, cancel := context.WithCancel(ctx)
				cancel()
				ctx = c
			}
			if kind == "long" {
				rows[0].ES = ptr(strings.Repeat("x", 129))
			}
			if kind == "row_limit" {
				rows = make([]Row, 201)
			}
			if lot.Append(ctx, rows) == nil {
				t.Fatal("unsafe append accepted")
			}
			if _, e := lot.Seal(t.Context()); e == nil {
				t.Fatal("failed append later sealed as empty success")
			}
		})
	}
}
func TestForeignMarkerAndOrphanNeverAdopted(t *testing.T) {
	for _, kind := range []string{"marker", "orphan", "missing_ready"} {
		t.Run(kind, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "spool")
			s, e := Create(t.Context(), root, 4)
			if e != nil {
				t.Fatal(e)
			}
			lot, e := s.Begin(t.Context(), "2026-04-01")
			if e != nil {
				t.Fatal(e)
			}
			r, e := lot.Seal(t.Context())
			if e != nil {
				t.Fatal(e)
			}
			_ = s.Close()
			switch kind {
			case "marker":
				e = os.WriteFile(filepath.Join(root, "lease.lock"), []byte("foreign state"), 0600)
			case "orphan":
				id := strings.Repeat("a", 32)
				if id == r.ID {
					id = strings.Repeat("b", 32)
				}
				e = os.WriteFile(filepath.Join(root, id+".parquet"), []byte("orphan"), 0600)
			case "missing_ready":
				e = os.Remove(filepath.Join(root, r.ID+".parquet"))
			}
			if e != nil {
				t.Fatal(e)
			}
			if other, e := Open(t.Context(), root, 4); e == nil {
				_ = other.Close()
				t.Fatal("unknown or missing state adopted")
			}
		})
	}
}
func TestCrashHelper(t *testing.T) {
	if len(os.Args) < 4 || os.Args[len(os.Args)-3] != "--spool-crash" {
		return
	}
	root, phase := os.Args[len(os.Args)-2], os.Args[len(os.Args)-1]
	s, e := Create(context.Background(), root, 4)
	if e != nil {
		os.Exit(21)
	}
	lot, e := s.Begin(context.Background(), "2026-04-01")
	if e != nil {
		os.Exit(22)
	}
	if lot.Append(context.Background(), []Row{row()}) != nil {
		os.Exit(23)
	}
	if phase == "file_synced" {
		if lot.Stop() != nil {
			os.Exit(24)
		}
	}
	if phase == "abandoned" {
		if lot.Stop() != nil {
			os.Exit(26)
		}
		info, e := s.Inspect(context.Background())
		if e != nil || len(info.Lots) != 1 {
			os.Exit(27)
		}
		if _, e = s.Abandon(context.Background(), lot.id, info.Lots[0].AbandonToken); e != nil {
			os.Exit(28)
		}
	}
	if phase == "ready" {
		if _, e = lot.Seal(context.Background()); e != nil {
			os.Exit(25)
		}
	}
	os.Exit(17) // Deliberately bypass Close/defer; only synthetic test files.
}
func TestCrashReopenDoesNotAdoptPartial(t *testing.T) {
	for _, phase := range []string{"reading", "file_synced", "ready", "abandoned"} {
		t.Run(phase, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "spool")
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCrashHelper$", "--", "--spool-crash", root, phase)
			e := cmd.Run()
			if exit, ok := e.(*exec.ExitError); !ok || exit.ExitCode() != 17 {
				t.Fatal("crash fixture failed", e)
			}
			s, e := Open(t.Context(), root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			var id string
			if s.db.QueryRow("SELECT id FROM lots").Scan(&id) != nil {
				t.Fatal("lost allocation")
			}
			r, _, e := s.ReadReady(t.Context(), id)
			switch phase {
			case "ready":
				if e != nil || r.Rows != 1 {
					t.Fatal("positive committed ready inspection failed", e)
				}
			case "abandoned":
				if e == nil {
					t.Fatal("abandoned file became ready")
				}
				info := inspectOne(t, s)
				if info.State != "abandoned" {
					t.Fatal("committed abandonment lost")
				}
				fresh, e := s.Begin(t.Context(), "2026-04-01")
				if e != nil || fresh.seq <= info.Sequence || fresh.id == id {
					t.Fatal("restart reused old identity", e)
				}
				_ = fresh.Stop()
			default:
				if e == nil {
					t.Fatal("adopted interrupted file")
				}
				if _, e = s.Begin(t.Context(), "2026-04-01"); e == nil {
					t.Fatal("resumed across process/snapshot")
				}
			}
		})
	}
}
