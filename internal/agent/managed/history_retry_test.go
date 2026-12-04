package managed

import (
	"testing"
	"time"
)

func TestColdRetryBoundedWithoutExhaustion(t *testing.T) {
	var previous time.Duration
	for n := 1; n < 1000; n++ {
		low, high := coldRetryDelay(n, 0), coldRetryDelay(n, 1)
		if low < time.Minute || high > time.Hour || high < previous {
			t.Fatal(n, low, high)
		}
		if n > 1 && low == high {
			t.Fatal("no jitter", n)
		}
		previous = high
	}
	if coldRetryDelay(1000, 1) != time.Hour {
		t.Fatal("cap")
	}
}
