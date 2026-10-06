package webhook

import "time"

// Clock abstracts "now" so the dispatcher's backoff logic can be driven by
// a real clock in production and by a logical clock in the delivery
// benchmark. The benchmark jumps the logical clock straight to the next
// due retry instead of sleeping through real wall-clock backoff delays for
// 250,000 events; the retry math and the HTTP traffic are identical either
// way, only the passage of time between attempts is simulated, and this is
// disclosed in the README, not hidden.
type Clock interface {
	Now() time.Time
}

type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }

// LogicalClock only moves when told to.
type LogicalClock struct {
	now time.Time
}

func NewLogicalClock(start time.Time) *LogicalClock { return &LogicalClock{now: start} }
func (c *LogicalClock) Now() time.Time              { return c.now }
func (c *LogicalClock) SetNow(t time.Time)          { c.now = t }
