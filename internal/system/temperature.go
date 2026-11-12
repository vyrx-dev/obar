package system

// CPU temperature: the CPU card shows the package temperature beside its graph.
// The sensor is read only on card open and on the shared 2 s tick while that
// card is open, so nothing reads a sensor while every card is closed. There is
// no new dependency: sysfs files are read directly, and the first source that
// answers wins.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	hwmonRoot   = "/sys/class/hwmon"
	thermalRoot = "/sys/class/thermal"

	// Values outside this range are a bogus sensor, not a hot machine.
	cpuTemperatureMin = -40
	cpuTemperatureMax = 150
)

// cpuHwmonDrivers is the fallback order: Intel's coretemp, then the AMD package
// sensor, then the out-of-tree Zen driver. k10temp is the live one on the
// owner's Ryzen 5 5600H, so the card reports it there.
var cpuHwmonDrivers = []string{"coretemp", "k10temp", "zenpower"}

// CPUTemperature reads the CPU package temperature in whole degrees Celsius.
// It tries the hardware-monitor drivers above and then the x86_pkg_temp thermal
// zone, and reports an error when the machine exposes neither.
func CPUTemperature() (int, error) {
	return readCPUTemperature(hwmonRoot, thermalRoot)
}

func readCPUTemperature(hwmonDir, thermalDir string) (int, error) {
	for _, driver := range cpuHwmonDrivers {
		path, err := hwmonTemperaturePath(hwmonDir, driver)
		if err != nil {
			continue
		}
		if celsius, err := readTemperatureFile(path); err == nil {
			return celsius, nil
		}
	}
	if path, err := thermalTemperaturePath(thermalDir, "x86_pkg_temp"); err == nil {
		if celsius, err := readTemperatureFile(path); err == nil {
			return celsius, nil
		}
	}
	return 0, errors.New("no CPU temperature sensor")
}

// hwmonTemperaturePath finds the temperature input of the hwmon device whose
// name file matches driver.
func hwmonTemperaturePath(root, driver string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	// /sys/class/hwmon is unordered; a stable scan keeps the same sensor
	// selected from one read to the next.
	sort.Strings(names)
	for _, name := range names {
		directory := filepath.Join(root, name)
		driverName, err := os.ReadFile(filepath.Join(directory, "name"))
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(driverName)) != driver {
			continue
		}
		if path, err := hwmonTemperatureFile(directory); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("hwmon %s not found", driver)
}

// hwmonTemperatureFile prefers a sensor labelled Tdie over temp1. On AMD k10temp
// temp1 is Tctl, which carries a model-specific offset above the real die
// temperature; Tdie (temp2 on drivers that expose it) is the truer reading.
// Intel's coretemp labels temp1 "Package id 0" and has no Tdie, so temp1 stands.
func hwmonTemperatureFile(directory string) (string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		if !strings.HasPrefix(name, "temp") || !strings.HasSuffix(name, "_label") {
			continue
		}
		label, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(string(label)), "Tdie") {
			continue
		}
		input := filepath.Join(directory, strings.TrimSuffix(name, "_label")+"_input")
		if _, err := os.Stat(input); err == nil {
			return input, nil
		}
	}
	path := filepath.Join(directory, "temp1_input")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("no temperature input in %s", filepath.Base(directory))
}

// thermalTemperaturePath finds the zone whose type matches, and returns its
// temp file.
func thermalTemperaturePath(root, zoneType string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "thermal_zone") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		directory := filepath.Join(root, name)
		kind, err := os.ReadFile(filepath.Join(directory, "type"))
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(kind)) != zoneType {
			continue
		}
		path := filepath.Join(directory, "temp")
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("thermal zone %s not found", zoneType)
}

// readTemperatureFile parses a millidegree sysfs reading.
func readTemperatureFile(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return parseMilliDegrees(string(raw))
}

// parseMilliDegrees converts "62500" to 62 °C, rounding to the nearest degree,
// and clamps to a plausible range so a broken sensor cannot print nonsense.
func parseMilliDegrees(raw string) (int, error) {
	milli, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("temperature %q: %w", strings.TrimSpace(raw), err)
	}
	celsius := int((milli + 500) / 1000)
	if milli < 0 {
		celsius = int((milli - 500) / 1000)
	}
	if celsius < cpuTemperatureMin {
		celsius = cpuTemperatureMin
	}
	if celsius > cpuTemperatureMax {
		celsius = cpuTemperatureMax
	}
	return celsius, nil
}
