package system

import (
	"slices"
	"testing"
)

func TestSampleRingKeepsAgeOrder(t *testing.T) {
	ring := newSampleRing(3)
	if got := ring.samples(); got != nil {
		t.Fatalf("empty ring samples = %v, want nil", got)
	}
	ring.push(10)
	if got, want := ring.samples(), []int{10}; !slices.Equal(got, want) {
		t.Fatalf("one sample = %v, want %v", got, want)
	}
	ring.push(20)
	if got, want := ring.samples(), []int{10, 20}; !slices.Equal(got, want) {
		t.Fatalf("two samples = %v, want %v", got, want)
	}
	ring.push(30)
	if got, want := ring.samples(), []int{10, 20, 30}; !slices.Equal(got, want) {
		t.Fatalf("full ring samples = %v, want %v", got, want)
	}
	ring.push(40)
	if got, want := ring.samples(), []int{20, 30, 40}; !slices.Equal(got, want) {
		t.Fatalf("wrapped ring samples = %v, want %v", got, want)
	}
	ring.push(50)
	ring.push(60)
	if got, want := ring.samples(), []int{40, 50, 60}; !slices.Equal(got, want) {
		t.Fatalf("wrapped ring samples = %v, want %v", got, want)
	}
}

func TestSampleRingNeverGrows(t *testing.T) {
	ring := newSampleRing(CPUHistorySamples)
	for value := 0; value < CPUHistorySamples*3; value++ {
		ring.push(value % 101)
	}
	if got := len(ring.samples()); got != CPUHistorySamples {
		t.Fatalf("ring length = %d, want %d", got, CPUHistorySamples)
	}
}

func TestCPUSnapshotCopiesTheRing(t *testing.T) {
	client := &Client{history: newSampleRing(CPUHistorySamples)}
	client.snapshot = Snapshot{CPUPercent: 42, CPUOK: true}
	client.history.push(42)
	snapshot, trend := client.CPUSnapshot()
	if !slices.Equal(trend.CPU, []int{42}) || snapshot.CPUPercent != 42 {
		t.Fatalf("snapshot/trend = %d/%v", snapshot.CPUPercent, trend.CPU)
	}
	// A copy, not the live ring: a later tick must not change a read value.
	client.history.push(50)
	if !slices.Equal(trend.CPU, []int{42}) {
		t.Fatalf("previous trend changed to %v", trend.CPU)
	}
}
