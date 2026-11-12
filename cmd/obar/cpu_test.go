package main

import (
	"slices"
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
)

func testCPUSnapshot() system.Snapshot {
	return system.Snapshot{CPUPercent: 24, CPUOK: true, CPUThreads: 12}
}

func testCPUTrend() system.CPUTrend {
	return system.CPUTrend{CPU: []int{10, 20, 24}}
}

type fakeCPUSource struct {
	snapshot system.Snapshot
	trend    system.CPUTrend
	reads    int
}

func (f *fakeCPUSource) CPUSnapshot() (system.Snapshot, system.CPUTrend) {
	f.reads++
	return f.snapshot, f.trend
}

func testCPUCard(source *fakeCPUSource) cpuCard {
	return cpuCard{
		system: source,
		loadAverage: func() (system.LoadAverage, error) {
			return system.LoadAverage{One: 0.42, Five: 0.51, Fifteen: 0.60}, nil
		},
		temperature: func() (int, error) { return 48, nil },
	}
}

func cpuRowsByID(items []menu.Item) map[string]menu.Item {
	rows := make(map[string]menu.Item, len(items))
	for _, item := range items {
		rows[item.ID] = item
	}
	return rows
}

// TestCPUCardReadsOnlySharedSources: opening the card performs one snapshot
// read, one trend read, one load read and one temperature read, so it starts no
// ticker and runs no command of its own.
func TestCPUCardReadsOnlySharedSources(t *testing.T) {
	source := &fakeCPUSource{snapshot: testCPUSnapshot(), trend: testCPUTrend()}
	reads := map[string]int{}
	card := cpuCard{
		system: source,
		loadAverage: func() (system.LoadAverage, error) {
			reads["load"]++
			return system.LoadAverage{}, nil
		},
		temperature: func() (int, error) {
			reads["temperature"]++
			return 48, nil
		},
	}
	header, items := card.build()
	if source.reads != 1 {
		t.Fatalf("snapshot reads = %d, want 1", source.reads)
	}
	for _, name := range []string{"load", "temperature"} {
		if reads[name] != 1 {
			t.Fatalf("%s reads = %d, want 1", name, reads[name])
		}
	}
	if header != (menu.Header{}) {
		t.Fatalf("header = %+v, want none: the hero graph is the heading", header)
	}
	// hero, gap, detail.
	if len(items) != 3 {
		t.Fatalf("rows = %d, want 3: %+v", len(items), items)
	}
}

// TestCPUCardRows: the hero figure and graph, and one detail row with the load
// average, the thread count and the temperature.
func TestCPUCardRows(t *testing.T) {
	card := testCPUCard(&fakeCPUSource{snapshot: testCPUSnapshot(), trend: testCPUTrend()})
	_, items := card.build()
	rows := cpuRowsByID(items)

	hero, ok := rows[cpuChartID]
	if !ok {
		t.Fatalf("no hero chart: %+v", items)
	}
	if !hero.Chart || hero.Label != "cpu" || hero.Trailing != "24%" {
		t.Fatalf("hero = %+v", hero)
	}
	if hero.GraphHeight != theme.MenuChartGraphHeight || hero.SampleAxis != system.CPUHistorySamples {
		t.Fatalf("hero graph = %d px on %d samples", hero.GraphHeight, hero.SampleAxis)
	}
	if !slices.Equal(hero.Samples, testCPUTrend().CPU) {
		t.Fatalf("hero samples = %v", hero.Samples)
	}
	if hero.Critical {
		t.Fatal("24 % must not be critical")
	}
	if hero.Caption != "" {
		t.Fatalf("hero caption = %q, want the temperature on the detail row", hero.Caption)
	}

	detail := rows[cpuLoadID]
	if !detail.Note || detail.Label != "load" || detail.Trailing != "0.42/0.51/0.60" {
		t.Fatalf("detail row = %+v", detail)
	}
	if detail.Caption != "12 threads" || detail.CaptionValue != "48°C" || detail.CaptionCritical {
		t.Fatalf("detail caption = %q / %q critical=%v",
			detail.Caption, detail.CaptionValue, detail.CaptionCritical)
	}
	if detail.Height != theme.MenuNoteCaptionRowHeight {
		t.Fatalf("detail height = %d, want the two-line row %d", detail.Height, theme.MenuNoteCaptionRowHeight)
	}

	gap := rows[cpuGapID]
	if !gap.Spacer || gap.Height != theme.MenuSectionGap {
		t.Fatalf("section gap = %+v", gap)
	}
}

// TestCPUCardCritical: the module's 92 % threshold turns the hero critical and
// the card's 90 °C one turns the caption critical; the placeholder never does.
func TestCPUCardCritical(t *testing.T) {
	for _, test := range []struct {
		name    string
		percent int
		celsius int
		tempOK  bool
		ok      bool
		want    bool
	}{
		{"busy", 92, 48, true, true, true},
		{"normal", 91, 89, true, true, false},
		{"placeholder", 100, 100, false, false, false},
	} {
		source := &fakeCPUSource{snapshot: system.Snapshot{CPUPercent: test.percent, CPUOK: test.ok}}
		card := cpuCard{
			system:      source,
			loadAverage: func() (system.LoadAverage, error) { return system.LoadAverage{}, errNoLoad },
			temperature: func() (int, error) {
				if !test.tempOK {
					return 0, errNoLoad
				}
				return test.celsius, nil
			},
		}
		_, items := card.build()
		if got := items[0].Critical; got != test.want {
			t.Fatalf("%s: hero critical = %v, want %v", test.name, got, test.want)
		}
	}

	// A hot package turns the detail caption critical on its own.
	card := cpuCard{
		system:      &fakeCPUSource{snapshot: testCPUSnapshot()},
		loadAverage: func() (system.LoadAverage, error) { return system.LoadAverage{}, nil },
		temperature: func() (int, error) { return 90, nil },
	}
	_, items := card.build()
	detail := items[len(items)-1]
	if !detail.CaptionCritical || detail.CaptionValue != "90°C" {
		t.Fatalf("hot caption = %q critical=%v", detail.CaptionValue, detail.CaptionCritical)
	}
}

// TestCPUCardHidesMissingSegments: without a sensor or a thread count the
// caption keeps only what it has; without a readable loadavg the detail line
// keeps its label and drops the figures.
func TestCPUCardHidesMissingSegments(t *testing.T) {
	card := cpuCard{
		system:      &fakeCPUSource{snapshot: system.Snapshot{CPUPercent: 24, CPUOK: true}},
		loadAverage: func() (system.LoadAverage, error) { return system.LoadAverage{}, errNoLoad },
		temperature: func() (int, error) { return 0, errNoLoad },
	}
	_, items := card.build()
	detail := items[len(items)-1]
	if detail.Caption != "" || detail.CaptionValue != "" {
		t.Fatalf("caption = %q / %q, want hidden without a sensor or thread count", detail.Caption, detail.CaptionValue)
	}
	if detail.Trailing != "" {
		t.Fatalf("load figures = %q, want hidden", detail.Trailing)
	}

	// The thread count alone still produces a caption.
	card = testCPUCard(&fakeCPUSource{snapshot: testCPUSnapshot()})
	card.temperature = func() (int, error) { return 0, errNoLoad }
	_, items = card.build()
	if got := items[len(items)-1].Caption; got != "12 threads" {
		t.Fatalf("caption = %q, want the thread count only", got)
	}
	if got := items[len(items)-1].CaptionValue; got != "" {
		t.Fatalf("caption value = %q, want hidden without a sensor", got)
	}
}

// TestCPUCardPlaceholder: before the first sample the card still opens, with a
// dash instead of an invented zero.
func TestCPUCardPlaceholder(t *testing.T) {
	card := cpuCard{
		system:      &fakeCPUSource{},
		loadAverage: func() (system.LoadAverage, error) { return system.LoadAverage{}, errNoLoad },
		temperature: func() (int, error) { return 0, errNoLoad },
	}
	_, items := card.build()
	if len(items) != 3 {
		t.Fatalf("rows = %d, want hero, gap and detail: %+v", len(items), items)
	}
	if got := items[0].Trailing; got != "--" {
		t.Fatalf("placeholder hero = %q", got)
	}
	if got := items[len(items)-1].Caption; got != "" {
		t.Fatalf("placeholder caption = %q", got)
	}
}

func TestCPUPercentLabel(t *testing.T) {
	if got := cpuPercentLabel(0, true); got != "0%" {
		t.Fatalf("cpuPercentLabel(0) = %q", got)
	}
	if got := cpuPercentLabel(100, true); got != "100%" {
		t.Fatalf("cpuPercentLabel(100) = %q", got)
	}
	if got := cpuPercentLabel(0, false); got != "--" {
		t.Fatalf("cpuPercentLabel(placeholder) = %q", got)
	}
}

func TestFormatLoadAverage(t *testing.T) {
	if got := formatLoadAverage(system.LoadAverage{One: 0.42, Five: 0.51, Fifteen: 0.60}); got != "0.42/0.51/0.60" {
		t.Fatalf("formatLoadAverage() = %q", got)
	}
	if got := formatLoadAverage(system.LoadAverage{One: 12.5, Five: 3, Fifteen: 0}); got != "12.50/3.00/0.00" {
		t.Fatalf("formatLoadAverage() = %q", got)
	}
}

var errNoLoad = fakeError("no load average")

type fakeError string

func (e fakeError) Error() string { return string(e) }
