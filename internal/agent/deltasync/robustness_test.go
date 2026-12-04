package deltasync

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
)

type historySource struct {
	*memorySource
	after   []int64
	pages   int
	advance func()
}

func (s *historySource) Cycle(ctx context.Context, day string, after, overlap int64, limit int) (source.Cycle, error) {
	s.after = append(s.after, after)
	c, e := s.memorySource.Cycle(ctx, day, after, overlap, limit)
	c.MaxID = 200000
	return c, e
}
func (s *historySource) Delta(ctx context.Context, after int64, limit int) (source.Delta, error) {
	s.pages++
	if s.advance != nil {
		s.advance()
	}
	return s.memorySource.Delta(ctx, after, limit)
}
func TestEmptyBootstrapPinsHistoryAcrossRestart(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(strconv.FormatBool(legacy), func(t *testing.T) {
			r, mem, facts := runnerFixture(t)
			for i := 1; i <= 200000; i++ {
				mem.rows = append(mem.rows, fixtureRow(i, "2026-03-01"))
			}
			src := &historySource{memorySource: mem}
			r.Source = src
			if legacy {
				if e := r.Local.EnableSync(t.Context(), r.Target); e != nil {
					t.Fatal(e)
				}
				if e := r.Local.SaveSyncObservation(t.Context(), mem.day, nil); e != nil {
					t.Fatal(e)
				}
			}
			run(t, r)
			st, e := r.Local.SyncState(t.Context())
			if e != nil || st.Watermark != 200000 || src.pages != 0 || len(facts) != 0 {
				t.Fatalf("history not pinned: watermark=%d pages=%d facts=%d err=%v", st.Watermark, src.pages, len(facts), e)
			}
			if e = r.Local.Close(); e != nil {
				t.Fatal(e)
			}
			r.Local, e = spool.Open(t.Context(), mem.root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer r.Local.Close()
			mem.rows = append(mem.rows, fixtureRow(200001, mem.day))
			run(t, r)
			if src.after[len(src.after)-1] != 200000 || src.pages != 0 || len(facts) != 1 {
				t.Fatal("restart rescanned history", src.after, src.pages, len(facts))
			}
		})
	}
}

// Recreate the legacy v5 JSON, preserving already-confirmed hour checksums.
func TestLegacyZeroCursorDoesNotResendConfirmedSales(t *testing.T) {
	r, src, _ := runnerFixture(t)
	src.rows = append(src.rows, fixtureRow(1, src.day))
	run(t, r)
	if e := r.Local.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", filepath.ToSlash(filepath.Join(src.root, "state.db")))
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`UPDATE sync_state SET state=json_remove(json_set(state,'$.Watermark',0),'$.DeltaInitialized') WHERE singleton=1`)
	ce := db.Close()
	if e != nil || ce != nil {
		t.Fatal(e, ce)
	}
	r.Local, e = spool.Open(t.Context(), src.root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Local.Close()
	sent := 0
	send := r.Send
	r.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) { sent++; return send(ctx, id) }
	run(t, r)
	st, e := r.Local.SyncState(t.Context())
	if e != nil || st.Watermark != 1 || !st.DeltaInitialized || sent != 0 {
		t.Fatal("legacy migration resent confirmed sales", st.Watermark, sent, e)
	}
}

func TestFilteredPagesPersistWithoutSending(t *testing.T) {
	r, mem, facts := runnerFixture(t)
	run(t, r)
	for i := 1; i <= 2500; i++ {
		mem.rows = append(mem.rows, fixtureRow(i, "2026-03-01"))
	}
	run(t, r)
	st, e := r.Local.SyncState(t.Context())
	if e != nil || st.Watermark != 2500 || len(facts) != 0 {
		t.Fatal("filtered progress lost", st.Watermark, e)
	}
}
func TestEmptyPagesRespectBudget(t *testing.T) {
	r, mem, _ := runnerFixture(t)
	run(t, r)
	for i := 1; i <= 10000; i++ {
		mem.rows = append(mem.rows, fixtureRow(i, "2026-03-01"))
	}
	now := time.Now()
	r.Now = func() time.Time { return now }
	src := &historySource{memorySource: mem, advance: func() { now = now.Add(16 * time.Second) }}
	r.Source = src
	if e := r.Run(t.Context(), true, 30*time.Second); e != nil {
		t.Fatal(e)
	}
	st, _ := r.Local.SyncState(t.Context())
	if src.pages > 1 || st.Watermark == 0 || st.Watermark >= 10000 {
		t.Fatal("unbounded empty scan", src.pages, st.Watermark)
	}
	confirmed := st.Watermark
	if e := r.Local.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := spool.Open(t.Context(), mem.root, 4)
	if e != nil {
		t.Fatal(e)
	}
	r.Local = reopened
	defer reopened.Close()
	if e = r.Run(t.Context(), true, 30*time.Second); e != nil {
		t.Fatal(e)
	}
	if src.after[len(src.after)-1] != confirmed {
		t.Fatal("restart lost filtered cursor", src.after, confirmed)
	}
}
