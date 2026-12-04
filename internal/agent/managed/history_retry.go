package managed

import "time"

// Equal jitter preserves a one-minute floor and a strict sixty-minute ceiling.
// The exponent saturates, never the permission to retry. A restart retries the
// same durable part/key; it does not reset or re-read the pending generation.
func coldRetryDelay(failures int, jitter float64) time.Duration {
	base := time.Minute * time.Duration(1<<uint(min(max(failures-1, 0), 6)))
	base = min(base, time.Hour)
	low := max(time.Minute, base*3/4)
	return low + time.Duration(float64(base-low)*jitter)
}
