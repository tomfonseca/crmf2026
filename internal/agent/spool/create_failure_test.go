package spool

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/privatefs"
)

func TestBeginCreationFailureDoesNotRegisterLot(t *testing.T) {
	s, e := Create(t.Context(), filepath.Join(t.TempDir(), "spool"), 4)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.newFile = func(string) (*os.File, error) {
		return nil, privatefs.Diagnose("privatefs_criar_arquivo", privatefs.ErrPrivate, errors.New("synthetic"))
	}
	if _, e = s.Begin(t.Context(), "2026-04-01"); !errors.Is(e, ErrState) || privatefs.Detail(e) == "" {
		t.Fatal(e)
	}
	var count int
	if e = s.db.QueryRow("SELECT count(*) FROM lots").Scan(&count); e != nil || count != 0 {
		t.Fatalf("failed creation poisoned queue: count=%d err=%v", count, e)
	}
	s.newFile = privatefs.NewFile
	if _, e = s.Begin(t.Context(), "2026-04-01"); e != nil {
		t.Fatal(e)
	}
}
func TestBeginInsertFailureRemovesOnlyNewArtifact(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = s.db.Exec(`CREATE TRIGGER reject_lot BEFORE INSERT ON lots BEGIN SELECT RAISE(ABORT,'synthetic'); END`); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Begin(ctx, "2026-04-01"); e == nil {
		t.Fatal("insert unexpectedly succeeded")
	}
	entries, e := os.ReadDir(root)
	if e != nil || len(entries) != 2 {
		t.Fatalf("orphan after confirmed rollback: %v %v", entries, e)
	}
	if _, e = s.db.Exec("DROP TRIGGER reject_lot"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Begin(ctx, "2026-04-01"); e != nil {
		t.Fatal(e)
	}
}

func TestReadOnlyOpenNeverAbandonsMissingReading(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO lots(id,day,state) VALUES('0123456789abcdef0123456789abcdef','2026-04-01','reading')"); e != nil {
		t.Fatal(e)
	}
	_ = s.Close()
	s, e = open(ctx, root, 4, false, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	report, e := s.Inspect(ctx)
	if e != nil || report.Lots[0].State != "reading" {
		t.Fatalf("read-only mutated: %+v %v", report, e)
	}
}

func TestRecoverOnlyMissingEmptyReading(t *testing.T) {
	for _, present := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing", true: "present"}[present], func(t *testing.T) {
			ctx := t.Context()
			root := filepath.Join(t.TempDir(), "spool")
			s, e := Create(ctx, root, 4)
			if e != nil {
				t.Fatal(e)
			}
			id := "0123456789abcdef0123456789abcdef"
			if _, e = s.db.Exec("INSERT INTO lots(id,day,state) VALUES(?,'2026-04-01','reading')", id); e != nil {
				t.Fatal(e)
			}
			if present {
				f, e := privatefs.NewFile(filepath.Join(root, id+".parquet"))
				if e != nil {
					t.Fatal(e)
				}
				_ = f.Close()
			}
			_ = s.Close()
			s, e = Open(ctx, root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			report, e := s.Inspect(ctx)
			if e != nil {
				t.Fatal(e)
			}
			want := "abandoned"
			if present {
				want = "reading"
			}
			if len(report.Lots) != 1 || report.Lots[0].State != want {
				t.Fatalf("%+v", report)
			}
			_, e = s.Begin(ctx, "2026-04-02")
			if (e == nil) == present {
				t.Fatalf("present=%v begin=%v", present, e)
			}
		})
	}
}
