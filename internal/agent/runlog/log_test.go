package runlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/privatefs"
)

func fixture(t *testing.T, authority Authority) *Log {
	t.Helper()
	l, e := Open(filepath.Join(t.TempDir(), "logs"), authority)
	if e != nil {
		t.Fatal(e)
	}
	l.now = func() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { _ = l.Close() })
	return l
}
func content(t *testing.T, l *Log) []byte {
	t.Helper()
	entries, e := os.ReadDir(l.root)
	if e != nil {
		t.Fatal(e)
	}
	var result []byte
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".jsonl" {
			b, e := os.ReadFile(filepath.Join(l.root, entry.Name()))
			if e != nil {
				t.Fatal(e)
			}
			result = append(result, b...)
		}
	}
	return result
}
func TestPrivateJSONLClosedEventsAndExclusiveReopen(t *testing.T) {
	for _, authority := range []Authority{Agent, System} {
		t.Run(map[Authority]string{Agent: "agent", System: "updater"}[authority], func(t *testing.T) {
			l := fixture(t, authority)
			for e := Starting; e <= HeartbeatFailed; e++ {
				if l.Write(e) != nil {
					t.Fatal("append", e)
				}
			}
			before := content(t, l)
			if l.Write(Event(255)) == nil || !bytes.Equal(before, content(t, l)) {
				t.Fatal("arbitrary event accepted")
			}
			if other, e := Open(l.root, authority); e == nil {
				_ = other.Close()
				t.Fatal("second writer")
			}
			lines := bytes.Split(bytes.TrimSpace(before), []byte{'\n'})
			if len(lines) != int(HeartbeatFailed) {
				t.Fatal("missing lines")
			}
			for _, line := range lines {
				var row map[string]any
				if json.Unmarshal(line, &row) != nil || (len(row) != 4 && len(row) != 5) || row["component"] != l.component || row["event"] == "" || row["time"] == "" || row["level"] == "" {
					t.Fatal("not a bounded structured event")
				}
				if duration, ok := row["duration_ms"]; ok && duration != float64(0) {
					t.Fatal("unexpected duration", duration)
				}
			}
			if l.Close() != nil || l.Write(Ready) == nil {
				t.Fatal("closed writer reused")
			}
			again, e := Open(l.root, authority)
			if e != nil {
				t.Fatal(e)
			}
			defer func() { _ = again.Close() }()
			again.now = l.now
			if again.Write(Ready) != nil || !bytes.HasPrefix(content(t, again), before) {
				t.Fatal("reopen truncated/replaced original log")
			}
		})
	}
}
func TestDailyRetentionAndClockRollback(t *testing.T) {
	l := fixture(t, Agent)
	base := l.now()
	for day := 0; day < 20; day++ {
		stamp := base.AddDate(0, 0, day)
		l.now = func() time.Time { return stamp }
		if l.Write(CycleOK) != nil {
			t.Fatal("rotation", day)
		}
	}
	files, _, e := l.scan()
	if e != nil || len(files) != RetentionDays || !files[0].day.Equal(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("not fourteen UTC dates", files, e)
	}
	before := content(t, l)
	l.now = func() time.Time { return base }
	if !errors.Is(l.Write(Ready), ErrClock) || !bytes.Equal(before, content(t, l)) {
		t.Fatal("clock rollback rewrote/deleted history")
	}
	l.now = func() time.Time { return time.Time{} }
	if !errors.Is(l.Write(Ready), ErrClock) {
		t.Fatal("unavailable clock accepted")
	}
}
func TestBudgetEvictsOnlyOlderLogsAndNeverTruncatesCurrentDay(t *testing.T) {
	if MaxTotalBytes != 50_000_000 || MaxBytes*2 != MaxTotalBytes || RetentionDays != 14 {
		t.Fatal("production limits changed")
	}
	l := fixture(t, System)
	l.maximum = 1000
	for range 2 {
		if l.Write(CycleStarted) != nil {
			t.Fatal("fixture append")
		}
	}
	before := content(t, l)
	l.maximum = int64(len(before))
	if !errors.Is(l.Write(CycleStarted), ErrFull) || !bytes.Equal(before, content(t, l)) {
		t.Fatal("full current log truncated")
	}
	next := l.now().AddDate(0, 0, 1)
	l.now = func() time.Time { return next }
	if l.Write(Ready) != nil {
		t.Fatal("no room reclaimed from older day")
	}
	files, total, e := l.scan()
	if e != nil || len(files) != 1 || total > l.maximum {
		t.Fatal("budget not bounded", e)
	}
}
func TestForeignTamperedAndPartialInventoryIsPreserved(t *testing.T) {
	for _, mode := range []string{"foreign", "bad-date", "partial", "directory", "marker", "symlink", "root-replaced"} {
		t.Run(mode, func(t *testing.T) {
			l := fixture(t, System)
			if l.Write(Ready) != nil {
				t.Fatal("seed")
			}
			switch mode {
			case "foreign", "bad-date", "partial":
				name := map[string]string{"foreign": "secrets.bin", "bad-date": "2026-02-30.jsonl", "partial": "2026-11-28.jsonl"}[mode]
				f, e := l.newFile(filepath.Join(l.root, name))
				if e != nil {
					t.Fatal(e)
				}
				if _, e = f.WriteString("PRESERVE"); e != nil {
					t.Fatal(e)
				}
				_ = f.Close()
			case "directory":
				if privatefs.CreateSystem(filepath.Join(l.root, "2026-11-28.jsonl")) != nil {
					t.Fatal("fixture dir")
				}
			case "marker":
				if _, e := l.lease.WriteAt([]byte("wrong original"), 0); e != nil {
					t.Fatal("fixture marker")
				}
			case "symlink":
				target := filepath.Join(t.TempDir(), "outside")
				if os.WriteFile(target, []byte("outside\n"), 0600) != nil {
					t.Fatal("fixture target")
				}
				if e := os.Symlink(target, filepath.Join(l.root, "2026-11-28.jsonl")); e != nil {
					t.Skip("symlink creation unavailable")
				}
			case "root-replaced":
				// Windows can retain an open lease handle with delete sharing. Refusal of
				// the rename by the OS is also safe; no host permissions are changed.
				if e := os.Rename(l.root, l.root+"-original"); e != nil {
					t.Skip("OS prevents moving leased directory")
				}
				if privatefs.CreateSystem(l.root) != nil {
					t.Fatal("fixture replacement")
				}
			}
			before := content(t, l)
			if l.Write(CycleOK) == nil || !bytes.Equal(before, content(t, l)) {
				t.Fatal("tampered log adopted/repaired")
			}
		})
	}
}
func TestPartialInitializationAndMissingLeaseNeverHealed(t *testing.T) {
	for _, mode := range []string{"missing", "empty", "partial"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "logs")
			if privatefs.Create(path) != nil {
				t.Fatal("fixture")
			}
			if mode != "missing" {
				f, e := privatefs.NewFile(filepath.Join(path, "lease.lock"))
				if e != nil {
					t.Fatal(e)
				}
				if mode == "partial" {
					_, _ = f.WriteString("partial")
				}
				_ = f.Close()
			}
			if got, e := Open(path, Agent); e == nil {
				_ = got.Close()
				t.Fatal("partial log root healed")
			}
			if mode == "missing" {
				if _, e := os.Stat(filepath.Join(path, "lease.lock")); !os.IsNotExist(e) {
					t.Fatal("missing marker recreated")
				}
			}
		})
	}
}
func TestConcurrentAppendCompleteLines(t *testing.T) {
	l := fixture(t, Agent)
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for range 40 {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- l.Write(CycleOK) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	lines := bytes.Split(bytes.TrimSpace(content(t, l)), []byte{'\n'})
	if len(lines) != 40 {
		t.Fatal("lost events")
	}
	for _, line := range lines {
		if !json.Valid(line) {
			t.Fatal("interleaved/partial JSON")
		}
	}
}
func TestInvalidAuthorityAndUnsafeRootRefuseWithoutCreation(t *testing.T) {
	for _, authority := range []Authority{0, 255} {
		root := filepath.Join(t.TempDir(), "logs")
		if _, e := Open(root, authority); e == nil {
			t.Fatal("invalid authority")
		}
		if _, e := os.Stat(root); !os.IsNotExist(e) {
			t.Fatal("invalid authority created root")
		}
	}
	if _, e := Open("relative", Agent); e == nil {
		t.Fatal("relative log path")
	}
}
