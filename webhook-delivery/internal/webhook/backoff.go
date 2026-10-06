package webhook

import "time"

// MaxAttempts before an event is moved to the dead-letter queue. 15 mirrors
// the real-world shape of Stripe's own retry schedule, which keeps trying a
// failing endpoint for up to 3 days: a webhook consumer's endpoint being
// down for a few seconds is routine, not exceptional, so giving up early
// would mean permanently losing events over an ordinary blip.
const (
	MaxAttempts = 15
	baseDelay   = 1 * time.Second
	maxDelay    = 10 * time.Minute
)

// NextDelay is the exponential-backoff schedule after a given attempt
// number fails: 1s, 2s, 4s, 8s, ... capped at maxDelay. attempt is the
// 1-based number of the attempt that just failed; the return value is how
// long to wait before the next one.
func NextDelay(attempt int) time.Duration {
	d := baseDelay
	for i := 1; i < attempt; i++ {
		if d >= maxDelay {
			return maxDelay
		}
		d *= 2
	}
	if d > maxDelay {
		return maxDelay
	}
	return d
}
