package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/crmf/crmf/internal/shared/deviceclient"
)

func reportFailure(logs eventLog, stage, reason string) {
	if l, ok := logs.(interface{ Failure(string, string) }); ok {
		l.Failure(stage, reason)
	}
}
func coldFailure(reason string) (string, string) {
	stage, detail, ok := strings.Cut(reason, ":")
	if ok && stage == "send" {
		return "cold_send", safeFailureReason(detail)
	}
	switch reason {
	case "day_still_hot", "checksum_mismatch", "invalid":
		return "cold_receipt", reason
	case "spool", "state", "read":
		return "cold_" + reason, "local_state"
	default:
		return "cold_send", "unavailable"
	}
}
func safeFailureReason(reason string) string {
	switch reason {
	case "day_still_hot", "checksum_mismatch", "invalid", "canceled", "timeout", "identity_mismatch", "denied", "limited", "invalid_response", "unavailable", "local_state":
		return reason
	}
	if strings.HasPrefix(reason, "http_") && len(reason) == 8 {
		if n, e := strconv.Atoi(reason[5:]); e == nil && n >= 100 && n <= 599 {
			return reason
		}
	}
	return "local_state"
}
func heartbeatReason(e error) string { return deviceclient.FailureReason(e) }

type failureLimiter struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func (l *failureLimiter) report(stage, reason string, now time.Time, emit func(uint32, string)) {
	switch stage {
	case "heartbeat", "cold_send", "cold_receipt", "cold_spool", "cold_state", "cold_read":
	default:
		return
	}
	reason = safeFailureReason(reason)
	key := stage + ":" + reason
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[string]time.Time{}
	}
	if previous, ok := l.last[key]; ok && now.Sub(previous) < 15*time.Minute {
		return
	}
	l.last[key] = now
	id := uint32(104)
	if stage == "heartbeat" {
		id = 101
	}
	emit(id, fmt.Sprintf("Agente CRMF: etapa %s; motivo %s; nova tentativa agendada.", stage, reason))
}
