package system

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestParseCPUStat(t *testing.T) {
	input := strings.Join([]string{
		"cpu  100 20 30 400 50 6 7 8 0 0",
		"cpu0 60 10 10 200 20 3 3 4 0 0",
		"cpu1 40 10 20 200 30 3 4 4 0 0",
		"intr 12345 0 0",
		"cpu99 1 2 3 4 5",
	}, "\n")
	sample, err := parseCPUStat(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseCPUStat: %v", err)
	}
	if want := uint64(450); sample.aggregate.idle != want {
		t.Errorf("aggregate idle = %d, want %d (idle + iowait)", sample.aggregate.idle, want)
	}
	if want := uint64(621); sample.aggregate.total != want {
		t.Errorf("aggregate total = %d, want %d", sample.aggregate.total, want)
	}
	// Two cpuN lines before the first non-CPU line: the card's thread caption.
	if sample.threads != 2 {
		t.Errorf("threads = %d, want 2", sample.threads)
	}
}

func TestParseCPUStatMissingLine(t *testing.T) {
	if _, err := parseCPUStat(strings.NewReader("intr 1 2\n")); err == nil {
		t.Fatal("expected an error when the aggregate cpu line is missing")
	}
}

func TestParseCPUStatBadField(t *testing.T) {
	input := strings.Join([]string{
		"cpu  100 20 30 400 50 6 7 8 0 0",
		"cpu0 60 10 10 nope 20 3 3 4 0 0",
	}, "\n")
	// The per-core fields are not parsed, so the garbage line is only counted.
	sample, err := parseCPUStat(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseCPUStat: %v", err)
	}
	if sample.threads != 1 {
		t.Fatalf("threads = %d, want 1", sample.threads)
	}
}

// TestParseCPUStatThreadCount checks the caption's count: one per logical CPU,
// from the same read as the aggregate line.
func TestParseCPUStatThreadCount(t *testing.T) {
	lines := []string{"cpu  100 20 30 400 50 6 7 8 0 0"}
	for index := 0; index < 12; index++ {
		lines = append(lines, fmt.Sprintf("cpu%d 10 1 2 100 5 1 1 1 0 0", index))
	}
	lines = append(lines, "intr 1 2 3")
	sample, err := parseCPUStat(strings.NewReader(strings.Join(lines, "\n")))
	if err != nil {
		t.Fatalf("parseCPUStat: %v", err)
	}
	if sample.threads != 12 {
		t.Fatalf("threads = %d, want 12", sample.threads)
	}
}

func TestCPUUsage(t *testing.T) {
	tests := []struct {
		name                                     string
		previousIdle, previousTotal, idle, total uint64
		want                                     int
		ok                                       bool
	}{
		{"half busy", 1000, 2000, 1100, 2200, 50, true},
		{"fully idle", 1000, 2000, 1200, 2200, 0, true},
		{"fully busy", 1000, 2000, 1000, 2200, 100, true},
		{"idle greater than total", 0, 100, 200, 150, 0, true},
		{"counters did not advance", 1000, 2000, 1000, 2000, 0, false},
		{"counters went backwards", 1000, 2000, 900, 1900, 0, false},
	}
	for _, tt := range tests {
		got, ok := cpuUsage(tt.previousIdle, tt.previousTotal, tt.idle, tt.total)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%s: cpuUsage() = (%d, %v), want (%d, %v)", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestParseLoadAverage(t *testing.T) {
	load, err := parseLoadAverage(strings.NewReader("0.42 0.38 0.31 2/1234 5678\n"))
	if err != nil {
		t.Fatalf("parseLoadAverage: %v", err)
	}
	if load.One != 0.42 || load.Five != 0.38 || load.Fifteen != 0.31 {
		t.Fatalf("load = %+v, want 0.42 0.38 0.31", load)
	}
}

func TestParseLoadAverageFailures(t *testing.T) {
	for _, input := range []string{"", "0.42 0.38\n", "0.42 nope 0.31\n"} {
		if _, err := parseLoadAverage(strings.NewReader(input)); err == nil {
			t.Fatalf("parseLoadAverage(%q) = no error, want one", input)
		}
	}
}

func TestParseMemInfo(t *testing.T) {
	input := strings.Join([]string{
		"MemTotal:       15755208 kB",
		"MemFree:          970060 kB",
		"MemAvailable:    9482440 kB",
	}, "\n")
	total, available, err := parseMemInfo(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseMemInfo: %v", err)
	}
	if total != 15755208 || available != 9482440 {
		t.Errorf("got total=%d available=%d, want 15755208 and 9482440", total, available)
	}
}

func TestParseMemInfoMissingField(t *testing.T) {
	if _, _, err := parseMemInfo(strings.NewReader("MemTotal: 100 kB\n")); err == nil {
		t.Fatal("expected an error when MemAvailable is missing")
	}
}

func TestMemoryGiB(t *testing.T) {
	tests := []struct {
		name        string
		totalKB     uint64
		availableKB uint64
		want        float64
	}{
		{"live machine", 15755208, 9482440, 5.98},
		{"available above total is clamped", 1000, 2000, 0},
		{"zero used", 1048576, 1048576, 0},
	}
	for _, tt := range tests {
		got := memoryGiB(tt.totalKB, tt.availableKB)
		if math.Abs(got-tt.want) > 0.0001 {
			t.Errorf("%s: memoryGiB() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestDiskPercent(t *testing.T) {
	tests := []struct {
		name          string
		blocks, bfree uint64
		want          int
		ok            bool
	}{
		{"live root", 120426304, 43508737, 63, true},
		{"exact half", 200, 100, 50, true},
		{"floor", 3, 1, 66, true},
		{"full", 100, 0, 100, true},
		{"empty", 100, 100, 0, true},
		{"bfree above blocks is clamped", 100, 150, 0, true},
		{"no blocks", 0, 0, 0, false},
	}
	for _, tt := range tests {
		got, ok := diskPercent(tt.blocks, tt.bfree)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%s: diskPercent() = (%d, %v), want (%d, %v)", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}
