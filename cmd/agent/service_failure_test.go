package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

func TestFailureLimiterConcurrentVocabularyAndStages(t *testing.T) {
	var l failureLimiter
	now := time.Unix(1800000000, 0)
	var messages []string
	emit := func(_ uint32, s string) { messages = append(messages, s) }
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() { defer wg.Done(); l.report("cold_send", "http_404", now, emit) }()
	}
	wg.Wait()
	l.report("cold_send", "http_404", now.Add(15*time.Minute-time.Nanosecond), emit)
	if len(messages) != 1 {
		t.Fatal(messages)
	}
	l.report("cold_send", "http_404", now.Add(15*time.Minute), emit)
	l.report("heartbeat", "http_404", now, emit)
	l.report("cold_receipt", "checksum_mismatch", now, emit)
	l.report("cold_send", "ERP PASSWORD synthetic", now, emit)
	if len(messages) != 5 || strings.Contains(strings.Join(messages, ""), "PASSWORD") {
		t.Fatal(messages)
	}
	for _, s := range []string{"spool", "state", "read", "send:http_404", "day_still_hot", "checksum_mismatch", "unknown secret"} {
		stage, reason := coldFailure(s)
		l.report(stage, reason, now.Add(time.Hour), emit)
	}
	if cold, reason := coldFailure("send:http_404"); cold != "cold_send" || reason != "http_404" {
		t.Fatal(cold, reason)
	}
}

type failureProbe struct{ stage, reason string }

func (*failureProbe) Write(runlog.Event) error       { return nil }
func (p *failureProbe) Failure(stage, reason string) { p.stage, p.reason = stage, reason }

type failedPresence struct{}

func (failedPresence) Observe(context.Context, agentcontrol.Heartbeat) (agentcontrol.Config, error) {
	return agentcontrol.Config{}, errors.New("synthetic ERP secret")
}
func (failedPresence) QueueOnce(context.Context) error { return nil }
func TestHeartbeatFailureReportsReasonBeforeReturning(t *testing.T) {
	p := &failureProbe{}
	if _, e := presenceCycleResult(t.Context(), failedPresence{}, agentcontrol.Heartbeat{}, p); e == nil || p.stage != "heartbeat" || p.reason != "local_state" {
		t.Fatal(p, e)
	}
}
