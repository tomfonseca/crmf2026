package managed

import "time"

// Null or out-of-range policy retains the last accepted interval (initially
// the profile). Check seconds before conversion so even huge values cannot
// overflow a duration or bypass the local 10s floor / 24h ceiling.
func selectQueueInterval(current time.Duration, seconds *int) time.Duration {
	if seconds == nil || *seconds < 10 || *seconds > 86400 {
		return current
	}
	return time.Duration(*seconds) * time.Second
}
