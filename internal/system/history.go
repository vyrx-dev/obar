package system

// CPU history: the CPU card draws the last minute as a sparkline. The shared 2 s
// tick appends the aggregate percentage to a fixed 30-sample ring, so the card
// opens with a populated graph instead of starting its own history. The ring
// allocates once and never grows, and a closed card costs one append per tick.

// CPUHistorySamples is the card's fixed time axis: 30 samples at the shared 2 s
// tick, so the CPU graph covers one minute.
const CPUHistorySamples = 30

// CPUTrend is the recorded CPU trend, oldest sample first.
type CPUTrend struct {
	CPU []int
}

// sampleRing is a fixed-size ring of percentages. push overwrites the oldest
// sample once it is full; samples returns a copy in age order.
type sampleRing struct {
	values []int
	next   int
	filled bool
}

func newSampleRing(capacity int) sampleRing {
	if capacity < 0 {
		capacity = 0
	}
	return sampleRing{values: make([]int, capacity)}
}

func (r *sampleRing) push(value int) {
	if len(r.values) == 0 {
		return
	}
	r.values[r.next] = value
	r.next = (r.next + 1) % len(r.values)
	if r.next == 0 {
		r.filled = true
	}
}

// samples returns the recorded values oldest first. A ring that is still
// filling returns only the samples it has taken.
func (r *sampleRing) samples() []int {
	if len(r.values) == 0 {
		return nil
	}
	if !r.filled {
		return append([]int(nil), r.values[:r.next]...)
	}
	ordered := make([]int, 0, len(r.values))
	ordered = append(ordered, r.values[r.next:]...)
	return append(ordered, r.values[:r.next]...)
}

// CPUSnapshot returns the last sample and the recorded trend under one lock, so
// the card's header value and its newest graph point always come from the same
// tick.
func (c *Client) CPUSnapshot() (Snapshot, CPUTrend) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot, CPUTrend{CPU: c.history.samples()}
}
