package realclock

import (
	"testing"
	"time"
)

func TestSleepIsPrecise(t *testing.T) {
	var c Clock
	for _, d := range []time.Duration{100 * time.Microsecond, 3 * time.Millisecond} {
		start := c.Now()
		c.Sleep(d)
		if got := time.Since(start); got < d || got > d+300*time.Microsecond {
			t.Errorf("Sleep(%v) tardó %v", d, got)
		}
	}
}
