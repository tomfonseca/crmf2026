package runlog

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestCycleResultIncludesMeasuredDuration(t *testing.T) {
	l := fixture(t, Agent)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	if e := l.Write(CycleStarted); e != nil {
		t.Fatal(e)
	}
	now = now.Add(1234 * time.Millisecond)
	if e := l.Write(CycleFailed); e != nil {
		t.Fatal(e)
	}
	lines := bytes.Split(bytes.TrimSpace(content(t, l)), []byte{'\n'})
	var result struct {
		Event    string `json:"event"`
		Duration int64  `json:"duration_ms"`
	}
	if e := json.Unmarshal(lines[len(lines)-1], &result); e != nil || result.Event != "cycle_failed" || result.Duration != 1234 {
		t.Fatal(result, e)
	}
}
