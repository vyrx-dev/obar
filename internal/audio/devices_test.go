package audio

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

const sinksFixture = `[
  {"name":"usb-sink","description":"Audiocular Spark Analog Stereo","active_port":"analog-output",
   "properties":{"node.nick":"Audiocular Spark","device.icon_name":"audio-card-analog","device.bus":"usb","device.class":"sound"},
   "ports":[{"name":"analog-output","description":"Analog Output","availability":"availability unknown"}]},
  {"name":"pci-sink","description":"Ryzen HD Audio Controller Analog Stereo","active_port":"analog-output-speaker",
   "properties":{"node.nick":"ALC294 Analog","device.icon_name":"audio-card-analog","device.bus":"pci","device.class":"sound"},
   "ports":[
     {"name":"analog-output-speaker","description":"Speakers","availability":"availability unknown"},
     {"name":"analog-output-headphones","description":"Headphones","availability":"not available"}
   ]},
  {"name":"usb-sink","description":"Duplicate","properties":{"device.class":"sound"}}
]`

const sourcesFixture = `[
  {"name":"usb-monitor","description":"Monitor of Audiocular Spark","active_port":"analog-output",
   "properties":{"node.nick":"Audiocular Spark","device.class":"monitor"}},
  {"name":"usb-mic","description":"Audiocular Spark Mono","active_port":"analog-input",
   "properties":{"node.nick":"Audiocular Spark","device.icon_name":"audio-card-analog","device.bus":"usb","device.class":"sound"},
   "ports":[{"name":"analog-input","description":"Analog Input","availability":"availability unknown"}]},
  {"name":"pci-mic","description":"Ryzen HD Audio Controller Analog Stereo","active_port":"analog-input-mic",
   "properties":{"node.nick":"ALC294 Analog","device.icon_name":"audio-card-analog","device.bus":"pci","device.class":"sound"},
   "ports":[{"name":"analog-input-mic","description":"Microphone","availability":"availability unknown"}]}
]`

func TestParseDevicesFiltersMarksAndDeduplicates(t *testing.T) {
	devices, err := parseDevices([]byte(sinksFixture), []byte(sourcesFixture), "pci-sink", "usb-mic")
	if err != nil {
		t.Fatal(err)
	}
	if !devices.OK {
		t.Fatal("devices not marked available")
	}
	if len(devices.Outputs) != 2 || len(devices.Inputs) != 2 {
		t.Fatalf("outputs/inputs = %d/%d, want 2/2 (monitor and duplicate dropped)",
			len(devices.Outputs), len(devices.Inputs))
	}
	usbSink, pciSink := devices.Outputs[0], devices.Outputs[1]
	if usbSink.Name != "usb-sink" || usbSink.Label != "Audiocular Spark" || usbSink.Default {
		t.Fatalf("usb sink = %+v", usbSink)
	}
	if usbSink.Detail != "USB" {
		t.Fatalf("usb sink detail = %q, want USB", usbSink.Detail)
	}
	if pciSink.Name != "pci-sink" || !pciSink.Default || pciSink.Detail != "Speakers" {
		t.Fatalf("pci sink = %+v", pciSink)
	}
	usbMic, pciMic := devices.Inputs[0], devices.Inputs[1]
	if usbMic.Name != "usb-mic" || !usbMic.Default || usbMic.Detail != "USB" ||
		usbMic.Label != "Audiocular Spark Mono" {
		t.Fatalf("usb mic = %+v", usbMic)
	}
	if pciMic.Name != "pci-mic" || pciMic.Default || pciMic.Detail != "Microphone" ||
		pciMic.Label != "Ryzen HD Audio Controller Analog Stereo" {
		t.Fatalf("pci mic = %+v", pciMic)
	}
	if devices.DefaultSink != "pci-sink" || devices.DefaultSource != "usb-mic" {
		t.Fatalf("defaults = %q/%q", devices.DefaultSink, devices.DefaultSource)
	}
}

func TestParseDevicesMissingDefaultAndEmptyLists(t *testing.T) {
	devices, err := parseDevices([]byte(`[{"name":"only","description":"Only Sink","properties":{}}]`), []byte(`[]`), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(devices.Outputs) != 1 || len(devices.Inputs) != 0 {
		t.Fatalf("devices = %+v", devices)
	}
	if devices.Outputs[0].Default {
		t.Fatal("a missing default name must not mark a device")
	}

	devices, err = parseDevices([]byte(`[]`), []byte(`[]`), "", "")
	if err != nil || len(devices.Outputs) != 0 || len(devices.Inputs) != 0 || !devices.OK {
		t.Fatalf("empty lists = %+v / %v", devices, err)
	}
}

func TestParseDevicesRejectsBrokenJSON(t *testing.T) {
	if _, err := parseDevices([]byte(`{`), []byte(`[]`), "", ""); err == nil {
		t.Fatal("broken sink JSON must fail")
	}
	if _, err := parseDevices([]byte(`[]`), []byte(`{"name":`), "", ""); err == nil {
		t.Fatal("broken source JSON must fail")
	}
}

// fakeAudioPath writes pactl and wpctl shims that log every invocation. The
// fail file makes pactl exit non-zero so the unavailable state is covered.
func fakeAudioPath(t *testing.T) (logPath, failPath string) {
	t.Helper()
	dir := t.TempDir()
	logPath = dir + "/calls.log"
	failPath = dir + "/fail"
	sinks := dir + "/sinks.json"
	sources := dir + "/sources.json"
	inputs := dir + "/sink-inputs.json"
	if err := os.WriteFile(sinks, []byte(sinksFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sources, []byte(sourcesFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inputs, []byte(streamsFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	pactl := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> " + logPath + "\n" +
		"if [ -f " + failPath + " ]; then echo boom >&2; exit 1; fi\n" +
		"case \"$1\" in\n" +
		"  -f) case \"$4\" in sinks) cat " + sinks + " ;; sources) cat " + sources + " ;; sink-inputs) cat " + inputs + " ;; esac ;;\n" +
		"  get-default-sink) printf '%s\\n' pci-sink ;;\n" +
		"  get-default-source) printf '%s\\n' usb-mic ;;\n" +
		"esac\n"
	wpctl := "#!/bin/sh\n" +
		"printf 'wpctl %s\\n' \"$*\" >> " + logPath + "\n" +
		"case \"$1\" in\n" +
		"  get-volume) case \"$2\" in @DEFAULT_AUDIO_SOURCE@) printf 'Volume: 0.40\\n' ;; *) printf 'Volume: 0.85\\n' ;; esac ;;\n" +
		"esac\n"
	for name, body := range map[string]string{"pactl": pactl, "wpctl": wpctl} {
		if err := os.WriteFile(dir+"/"+name, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return logPath, failPath
}

func testClient() (*Client, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	return &Client{
		updates: make(chan struct{}, 1),
		wake:    make(chan struct{}, 1),
		ctx:     ctx,
		cancel:  cancel,
	}, cancel
}

func TestDefaultCheckReadsDevicesWithAClosedCard(t *testing.T) {
	logPath, _ := fakeAudioPath(t)
	c, cancel := testClient()
	defer cancel()
	go c.worker()

	c.requestDefaultCheck()
	waitForLog(t, logPath, "-f json list sinks")
	cancel()
	c.Close()
}

func TestListDevicesAndFailure(t *testing.T) {
	logPath, failPath := fakeAudioPath(t)
	c, cancel := testClient()
	defer cancel()

	c.listDevices()
	devices := c.DeviceSnapshot()
	if !devices.OK || len(devices.Outputs) != 2 || len(devices.Inputs) != 2 {
		t.Fatalf("devices = %+v", devices)
	}

	if err := os.WriteFile(failPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	c.listDevices()
	if c.DeviceSnapshot().OK {
		t.Fatal("a failed pactl read must mark devices unavailable")
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(log), "-f json list sinks") < 2 {
		t.Fatalf("pactl calls = %q", log)
	}
}

func TestSetDefaultDeviceUsesStableNames(t *testing.T) {
	logPath, _ := fakeAudioPath(t)
	c, cancel := testClient()
	defer cancel()
	go c.worker()

	c.SetDefaultDevice("usb-sink", SinkDevice)
	waitForLog(t, logPath, "set-default-sink usb-sink")
	c.SetDefaultDevice("pci-mic", SourceDevice)
	waitForLog(t, logPath, "set-default-source pci-mic")
	log := readLog(t, logPath)
	for _, want := range []string{"set-default-sink usb-sink", "set-default-source pci-mic"} {
		if !strings.Contains(log, want) {
			t.Fatalf("missing %q in %q", want, log)
		}
	}
	cancel()
	c.Close()
}

func TestSourceLevelsUseTheSourceNode(t *testing.T) {
	logPath, _ := fakeAudioPath(t)
	c, cancel := testClient()
	defer cancel()
	go c.worker()

	c.SetSourceVolume(40)
	waitForLog(t, logPath, "set-volume @DEFAULT_AUDIO_SOURCE@ 40%")
	c.ToggleSourceMute()
	waitForLog(t, logPath, "set-mute @DEFAULT_AUDIO_SOURCE@ toggle")

	volume, muted, ok := c.SourceSnapshot()
	if volume != 40 || muted {
		t.Fatalf("source snapshot = %d/%v/%v", volume, muted, ok)
	}
	cancel()
	c.Close()
}

func TestWatchCardReadsOnlyWhileOpen(t *testing.T) {
	logPath, _ := fakeAudioPath(t)
	c, cancel := testClient()
	defer cancel()
	go c.worker()

	c.WatchCard(false)
	time.Sleep(100 * time.Millisecond)
	if log := readLog(t, logPath); strings.Contains(log, "list sinks") {
		t.Fatalf("a closed card read the device list: %q", log)
	}

	c.WatchCard(true)
	waitForLog(t, logPath, "-f json list sinks")
	if err := os.WriteFile(logPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	c.WatchCard(false)
	time.Sleep(100 * time.Millisecond)
	if log := readLog(t, logPath); strings.Contains(log, "list sinks") {
		t.Fatalf("closing the card did not stop device reads: %q", log)
	}
	cancel()
	c.Close()
}

func waitForLog(t *testing.T, path, fragment string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if strings.Contains(readLog(t, path), fragment) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%q never appeared in %q", fragment, readLog(t, path))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	data, _ := os.ReadFile(path)
	return string(data)
}

// defaultFixtures is the parsed form of the fake pactl fixture, used to drive
// the default comparison without any subprocess.
func defaultFixtures(t *testing.T) Devices {
	t.Helper()
	devices, err := parseDevices([]byte(sinksFixture), []byte(sourcesFixture), "usb-sink", "usb-mic")
	if err != nil {
		t.Fatal(err)
	}
	return devices
}

func TestDefaultChangeBaselineIsSilent(t *testing.T) {
	c, cancel := testClient()
	defer cancel()
	c.deviceChanges = make(chan DeviceChange, 4)

	c.compareDefaults(Devices{Outputs: []Device{{Name: "usb-sink", Label: "USB"}}, DefaultSink: "usb-sink"})
	if !c.defaultInit {
		t.Fatal("the first device read did not establish the baseline")
	}
	if c.lastSinkName != "usb-sink" || c.lastSourceName != "" {
		t.Fatalf("baseline = %q/%q, want usb-sink and no source", c.lastSinkName, c.lastSourceName)
	}
	if len(c.deviceChanges) != 0 {
		t.Fatalf("the first read emitted %d changes, want none", len(c.deviceChanges))
	}
}

func TestExternalDefaultSinkSwitchEmitsOneOutputChange(t *testing.T) {
	c, cancel := testClient()
	defer cancel()
	c.deviceChanges = make(chan DeviceChange, 4)
	devices := defaultFixtures(t)
	c.compareDefaults(devices)

	switched := devices
	switched.DefaultSink = "pci-sink"
	c.compareDefaults(switched)

	if len(c.deviceChanges) != 1 {
		t.Fatalf("emitted %d changes, want exactly one", len(c.deviceChanges))
	}
	change := <-c.deviceChanges
	if change.Kind != SinkDevice || change.Device.Name != "pci-sink" || change.Device.Label != "ALC294 Analog" {
		t.Fatalf("change = %+v, want the pci sink", change)
	}
	if c.lastSinkName != "pci-sink" {
		t.Fatalf("last sink = %q, want pci-sink", c.lastSinkName)
	}

	// The same list read again is a no-op: one switch, one toast.
	c.compareDefaults(switched)
	if len(c.deviceChanges) != 0 {
		t.Fatalf("an unchanged read emitted %d duplicate changes", len(c.deviceChanges))
	}
}

func TestExternalDefaultSourceSwitchEmitsOneInputChange(t *testing.T) {
	c, cancel := testClient()
	defer cancel()
	c.deviceChanges = make(chan DeviceChange, 4)
	devices := defaultFixtures(t)
	c.compareDefaults(devices)

	switched := devices
	switched.DefaultSource = "pci-mic"
	c.compareDefaults(switched)

	if len(c.deviceChanges) != 1 {
		t.Fatalf("emitted %d changes, want exactly one", len(c.deviceChanges))
	}
	change := <-c.deviceChanges
	if change.Kind != SourceDevice || change.Device.Name != "pci-mic" {
		t.Fatalf("change = %+v, want the pci source", change)
	}

	c.compareDefaults(switched)
	if len(c.deviceChanges) != 0 {
		t.Fatalf("an unchanged read emitted %d duplicate changes", len(c.deviceChanges))
	}
}

func TestDefaultComparisonIgnoresEmptyAndUnknownDefaults(t *testing.T) {
	c, cancel := testClient()
	defer cancel()
	c.deviceChanges = make(chan DeviceChange, 4)
	devices := defaultFixtures(t)
	c.compareDefaults(devices)

	// A read with no default name must not clear the baseline or emit.
	c.compareDefaults(Devices{OK: true, Attempted: true})
	if len(c.deviceChanges) != 0 {
		t.Fatalf("an empty default emitted %d changes", len(c.deviceChanges))
	}
	if c.lastSinkName != "usb-sink" || c.lastSourceName != "usb-mic" {
		t.Fatalf("baseline moved on an empty read: %q/%q", c.lastSinkName, c.lastSourceName)
	}

	// A switch to a node missing from the list updates the baseline silently.
	c.compareDefaults(Devices{OK: true, Attempted: true, DefaultSink: "ghost-sink"})
	if len(c.deviceChanges) != 0 {
		t.Fatalf("an unknown default emitted %d changes", len(c.deviceChanges))
	}
	if c.lastSinkName != "ghost-sink" {
		t.Fatalf("last sink = %q, want ghost-sink", c.lastSinkName)
	}

	// A node present but with no label is skipped as well.
	c.compareDefaults(Devices{OK: true, Attempted: true, Outputs: []Device{{Name: "unlabelled"}}, DefaultSink: "unlabelled"})
	if len(c.deviceChanges) != 0 {
		t.Fatalf("an unlabelled default emitted %d changes", len(c.deviceChanges))
	}
}

func TestDeviceChangeChannelIsBufferedAndNonBlocking(t *testing.T) {
	c, cancel := testClient()
	defer cancel()
	c.deviceChanges = make(chan DeviceChange, 4)

	for index := 0; index < 10; index++ {
		c.emitDeviceChange(DeviceChange{Kind: SinkDevice, Device: Device{Name: "sink"}})
	}
	if len(c.deviceChanges) != cap(c.deviceChanges) {
		t.Fatalf("buffered changes = %d, want the full %d capacity", len(c.deviceChanges), cap(c.deviceChanges))
	}
}

// TestListDevicesEmitsOnlyAfterTheBaseline drives the real pactl shim so the
// compare hook inside storeDevices is covered, not just compareDefaults.
func TestListDevicesEmitsOnlyAfterTheBaseline(t *testing.T) {
	dir := t.TempDir()
	sinkDefault := dir + "/sink-default"
	sourceDefault := dir + "/source-default"
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(sinkDefault, "usb-sink\n")
	write(sourceDefault, "usb-mic\n")
	write(dir+"/sinks.json", sinksFixture)
	write(dir+"/sources.json", sourcesFixture)

	pactl := "#!/bin/sh\n" +
		"case \"$1\" in\n" +
		"  -f) case \"$4\" in sinks) cat " + dir + "/sinks.json ;; sources) cat " + dir + "/sources.json ;; esac ;;\n" +
		"  get-default-sink) cat " + sinkDefault + " ;;\n" +
		"  get-default-source) cat " + sourceDefault + " ;;\n" +
		"esac\n"
	if err := os.WriteFile(dir+"/pactl", []byte(pactl), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))

	c, cancel := testClient()
	defer cancel()
	c.deviceChanges = make(chan DeviceChange, 4)

	// The first successful read is the silent baseline.
	c.listDevices()
	if len(c.deviceChanges) != 0 {
		t.Fatalf("the baseline read emitted %d changes", len(c.deviceChanges))
	}

	// One external sink switch emits exactly one output change.
	write(sinkDefault, "pci-sink\n")
	c.listDevices()
	if len(c.deviceChanges) != 1 {
		t.Fatalf("the sink switch emitted %d changes, want one", len(c.deviceChanges))
	}
	if change := <-c.deviceChanges; change.Kind != SinkDevice || change.Device.Name != "pci-sink" {
		t.Fatalf("change = %+v, want the pci sink", change)
	}

	// One external source switch emits exactly one input change.
	write(sourceDefault, "pci-mic\n")
	c.listDevices()
	if len(c.deviceChanges) != 1 {
		t.Fatalf("the source switch emitted %d changes, want one", len(c.deviceChanges))
	}
	if change := <-c.deviceChanges; change.Kind != SourceDevice || change.Device.Name != "pci-mic" {
		t.Fatalf("change = %+v, want the pci source", change)
	}

	// Re-reading the same defaults never duplicates a notification.
	c.listDevices()
	if len(c.deviceChanges) != 0 {
		t.Fatalf("an unchanged re-read emitted %d duplicates", len(c.deviceChanges))
	}
}
