package system

import (
	"math"
	"strings"
	"testing"
)

func TestParseCPUStat(t *testing.T) {
	input := strings.Join([]string{
		"cpu  100 20 30 400 50 6 7 8 0 0",
		"cpu0 60 10 10 200 20 3 3 4 0 0",
		"intr 12345 0 0",
	}, "\n")
	idle, total, err := parseCPUStat(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseCPUStat: %v", err)
	}
	if want := uint64(450); idle != want {
		t.Errorf("idle = %d, want %d (idle + iowait)", idle, want)
	}
	if want := uint64(621); total != want {
		t.Errorf("total = %d, want %d", total, want)
	}
}

func TestParseCPUStatMissingLine(t *testing.T) {
	if _, _, err := parseCPUStat(strings.NewReader("intr 1 2\n")); err == nil {
		t.Fatal("expected an error when the aggregate cpu line is missing")
	}
}

// TestParseCPUStatIgnoresGuestDoubleCount covers Linux's accounting rule:
// guest is already included in user and guest_nice in nice. Summing the whole
// line would count the 50 guest ticks again and report 66 % instead of 50 %.
func TestParseCPUStatIgnoresGuestDoubleCount(t *testing.T) {
	input := "cpu  50 0 0 50 0 0 0 0 50 0\n"
	idle, total, err := parseCPUStat(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseCPUStat: %v", err)
	}
	if idle != 50 || total != 100 {
		t.Fatalf("idle/total = %d/%d, want 50/100 (guest must not be summed)", idle, total)
	}
	usage, ok := cpuUsage(0, 0, idle, total)
	if !ok || usage != 50 {
		t.Fatalf("cpuUsage = %d/%v, want 50/true", usage, ok)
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
