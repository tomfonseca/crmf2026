package app

import "slices"

const (
	MinSyncIntervalSeconds     = 10
	MaxSyncIntervalSeconds     = 86400
	MaxHistoryMonths           = 12
	RealtimeMaxIntervalSeconds = 30
)

// validatePlanPolicy is shared by catalog writes and effective subscription limits.
func validatePlanPolicy(syncInterval, historyMonths int, modules []string) error {
	if syncInterval < MinSyncIntervalSeconds || syncInterval > MaxSyncIntervalSeconds ||
		historyMonths < 1 || historyMonths > MaxHistoryMonths ||
		(syncInterval <= RealtimeMaxIntervalSeconds && !slices.Contains(modules, "realtime")) {
		return ErrInvalidPlan
	}
	return nil
}
