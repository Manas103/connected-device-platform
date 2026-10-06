package webhook

import (
	"testing"
	"time"
)

func TestNextDelayDoublesUntilTheCap(t *testing.T) {
	want := []time.Duration{
		1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second,
		16 * time.Second, 32 * time.Second, 64 * time.Second,
	}
	for i, w := range want {
		if got := NextDelay(i + 1); got != w {
			t.Fatalf("NextDelay(%d) = %s, want %s", i+1, got, w)
		}
	}
}

func TestNextDelayNeverExceedsTheCap(t *testing.T) {
	for attempt := 1; attempt <= MaxAttempts+5; attempt++ {
		if got := NextDelay(attempt); got > maxDelay {
			t.Fatalf("NextDelay(%d) = %s, exceeds cap %s", attempt, got, maxDelay)
		}
	}
}

func TestNextDelayIsMonotonicallyNondecreasing(t *testing.T) {
	prev := time.Duration(0)
	for attempt := 1; attempt <= MaxAttempts; attempt++ {
		d := NextDelay(attempt)
		if d < prev {
			t.Fatalf("NextDelay(%d) = %s is less than previous %s", attempt, d, prev)
		}
		prev = d
	}
}
