package system

import (
	"os"
	"path/filepath"
	"testing"
)

// writeSensor lays out one fake sysfs entry, so the fallback order can be tested
// without reading this machine's real sensors.
func writeSensor(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestParseMilliDegrees(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want int
	}{
		{"62500\n", 63},
		{"62500", 63},
		{"62400", 62},
		{"62600", 63},
		{"0\n", 0},
		{"-5000\n", -5},
		// A bogus sensor is clamped instead of printed as-is.
		{"999000\n", cpuTemperatureMax},
		{"-999000\n", cpuTemperatureMin},
	} {
		got, err := parseMilliDegrees(test.raw)
		if err != nil {
			t.Fatalf("parseMilliDegrees(%q): %v", test.raw, err)
		}
		if got != test.want {
			t.Fatalf("parseMilliDegrees(%q) = %d, want %d", test.raw, got, test.want)
		}
	}
}

func TestParseMilliDegreesRejectsGarbage(t *testing.T) {
	for _, raw := range []string{"", "abc", "62.5"} {
		if _, err := parseMilliDegrees(raw); err == nil {
			t.Fatalf("parseMilliDegrees(%q) = no error, want one", raw)
		}
	}
}

func TestReadCPUTemperaturePrefersCoretemp(t *testing.T) {
	root := t.TempDir()
	writeSensor(t, filepath.Join(root, "hwmon0", "name"), "k10temp\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp1_input"), "62500\n")
	writeSensor(t, filepath.Join(root, "hwmon1", "name"), "coretemp\n")
	writeSensor(t, filepath.Join(root, "hwmon1", "temp1_input"), "70000\n")

	got, err := readCPUTemperature(root, filepath.Join(root, "thermal"))
	if err != nil {
		t.Fatalf("readCPUTemperature: %v", err)
	}
	if got != 70 {
		t.Fatalf("temperature = %d, want 70 from coretemp", got)
	}
}

func TestReadCPUTemperatureFallsBackToK10temp(t *testing.T) {
	root := t.TempDir()
	writeSensor(t, filepath.Join(root, "hwmon0", "name"), "acpitz\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp1_input"), "30000\n")
	writeSensor(t, filepath.Join(root, "hwmon3", "name"), "k10temp\n")
	writeSensor(t, filepath.Join(root, "hwmon3", "temp1_input"), "62500\n")

	got, err := readCPUTemperature(root, filepath.Join(root, "thermal"))
	if err != nil {
		t.Fatalf("readCPUTemperature: %v", err)
	}
	if got != 63 {
		t.Fatalf("temperature = %d, want 63 from k10temp", got)
	}
}

func TestReadCPUTemperatureFallsBackToThermalZone(t *testing.T) {
	root := t.TempDir()
	thermal := filepath.Join(root, "thermal")
	writeSensor(t, filepath.Join(thermal, "thermal_zone0", "type"), "acpitz\n")
	writeSensor(t, filepath.Join(thermal, "thermal_zone0", "temp"), "30000\n")
	writeSensor(t, filepath.Join(thermal, "thermal_zone1", "type"), "x86_pkg_temp\n")
	writeSensor(t, filepath.Join(thermal, "thermal_zone1", "temp"), "59000\n")
	// No hwmon tree at all: the thermal zone is the only source.
	got, err := readCPUTemperature(filepath.Join(root, "hwmon"), thermal)
	if err != nil {
		t.Fatalf("readCPUTemperature: %v", err)
	}
	if got != 59 {
		t.Fatalf("temperature = %d, want 59 from the x86_pkg_temp zone", got)
	}
}

func TestReadCPUTemperatureMissingSensor(t *testing.T) {
	root := t.TempDir()
	writeSensor(t, filepath.Join(root, "hwmon0", "name"), "acpitz\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp1_input"), "30000\n")
	writeSensor(t, filepath.Join(root, "thermal", "thermal_zone0", "type"), "acpitz\n")
	writeSensor(t, filepath.Join(root, "thermal", "thermal_zone0", "temp"), "30000\n")

	if _, err := readCPUTemperature(filepath.Join(root, "hwmon"), filepath.Join(root, "thermal")); err == nil {
		t.Fatal("a machine without a CPU sensor must report an error, not a fake value")
	}
}

func TestReadCPUTemperatureSkipsAnUnreadableSensor(t *testing.T) {
	root := t.TempDir()
	// coretemp exists but its reading is garbage; the next driver answers.
	writeSensor(t, filepath.Join(root, "hwmon0", "name"), "coretemp\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp1_input"), "nope\n")
	writeSensor(t, filepath.Join(root, "hwmon1", "name"), "k10temp\n")
	writeSensor(t, filepath.Join(root, "hwmon1", "temp1_input"), "48000\n")

	got, err := readCPUTemperature(root, filepath.Join(root, "thermal"))
	if err != nil {
		t.Fatalf("readCPUTemperature: %v", err)
	}
	if got != 48 {
		t.Fatalf("temperature = %d, want 48 from k10temp", got)
	}
}

// TestReadCPUTemperaturePrefersTdie: k10temp's temp1 is Tctl, which carries a
// model-specific offset on some Ryzen parts, so a Tdie sensor wins when the
// driver exposes one.
func TestReadCPUTemperaturePrefersTdie(t *testing.T) {
	root := t.TempDir()
	writeSensor(t, filepath.Join(root, "hwmon0", "name"), "k10temp\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp1_label"), "Tctl\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp1_input"), "95000\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp2_label"), "Tdie\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp2_input"), "68000\n")

	got, err := readCPUTemperature(root, filepath.Join(root, "thermal"))
	if err != nil {
		t.Fatalf("readCPUTemperature: %v", err)
	}
	if got != 68 {
		t.Fatalf("temperature = %d, want 68 from Tdie", got)
	}
}

func TestReadCPUTemperatureFallsBackToTctl(t *testing.T) {
	root := t.TempDir()
	writeSensor(t, filepath.Join(root, "hwmon0", "name"), "k10temp\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp1_label"), "Tctl\n")
	writeSensor(t, filepath.Join(root, "hwmon0", "temp1_input"), "95000\n")

	got, err := readCPUTemperature(root, filepath.Join(root, "thermal"))
	if err != nil {
		t.Fatalf("readCPUTemperature: %v", err)
	}
	if got != 95 {
		t.Fatalf("temperature = %d, want 95 from Tctl", got)
	}
}
