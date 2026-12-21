package audio

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseWpctlOutput(t *testing.T) {
	tests := []struct {
		name  string
		out   string
		want  int
		muted bool
		err   bool
	}{
		{"plain", "Volume: 0.85\n", 85, false, false},
		{"muted", "Volume: 0.85 [MUTED]\n", 85, true, false},
		{"full", "Volume: 1.00\n", 100, false, false},
		{"over amplified", "Volume: 1.50\n", 150, false, false},
		{"rounds up", "Volume: 0.856\n", 86, false, false},
		{"rounds down", "Volume: 0.854\n", 85, false, false},
		{"zero", "Volume: 0.00\n", 0, false, false},
		{"garbage", "error: no sink\n", 0, false, true},
		{"missing value", "Volume:\n", 0, false, true},
		{"not a number", "Volume: loud\n", 0, false, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			volume, muted, err := parseWpctlOutput(test.out)
			if test.err {
				if err == nil {
					t.Fatalf("expected an error, got %d/%v", volume, muted)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if volume != test.want || muted != test.muted {
				t.Fatalf("got %d/%v, want %d/%v", volume, muted, test.want, test.muted)
			}
		})
	}
}

func TestSetVolumeClampsAndKeepsOrder(t *testing.T) {
	c := &Client{wake: make(chan struct{}, 1)}

	c.SetVolume(140)
	if volume, set, steps := pendingVolume(c); !set || volume != 100 || steps != 0 {
		t.Fatalf("set(140) = %d/%v/%d, want 100/true/0", volume, set, steps)
	}

	c.StepVolume(2)
	if volume, _, _ := pendingVolume(c); volume != 100 {
		t.Fatalf("step over a pending target = %d, want the clamped target 100", volume)
	}

	c.StepVolume(-30)
	if volume, set, _ := pendingVolume(c); !set || volume != 0 {
		t.Fatalf("step down = %d/%v, want 0/true", volume, set)
	}

	c.SetVolume(-5)
	if volume, set, steps := pendingVolume(c); !set || volume != 0 || steps != 0 {
		t.Fatalf("set(-5) = %d/%v/%d, want 0/true/0", volume, set, steps)
	}

	// A relative step without a queued target stays a relative step, so the
	// existing wheel behaviour is unchanged.
	c.pendingMu.Lock()
	c.pendingSet = false
	c.pendingMu.Unlock()
	c.StepVolume(3)
	if volume, set, steps := pendingVolume(c); set || volume != 0 || steps != 3 {
		t.Fatalf("plain step = %d/%v/%d, want 0/false/3", volume, set, steps)
	}
}

func pendingVolume(c *Client) (volume int, set bool, steps int) {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	return c.pendingVolume, c.pendingSet, c.pendingSteps
}

// TestWorkerCoalescesSliderBurst drives a fake wpctl and checks that a burst of
// drag positions becomes a handful of absolute set-volume calls, ending on the
// last value, rather than one process per position.
func TestWorkerCoalescesSliderBurst(t *testing.T) {
	dir := t.TempDir()
	logPath := dir + "/calls.log"
	script := "#!/bin/sh\n" +
		"case \"$1\" in\n" +
		"  get-volume) printf 'Volume: 0.85\\n' ;;\n" +
		"  set-volume) printf '%s\\n' \"$*\" >> " + logPath + " ;;\n" +
		"esac\n"
	if err := os.WriteFile(dir+"/wpctl", []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &Client{
		updates:    make(chan struct{}, 1),
		wake:       make(chan struct{}, 1),
		deviceWake: make(chan struct{}, 1),
		ctx:        ctx,
		cancel:     cancel,
	}
	c.startWorkers()

	for percent := 0; percent <= 200; percent++ {
		c.SetVolume(percent % 101)
	}
	c.SetVolume(85)

	deadline := time.Now().Add(3 * time.Second)
	var calls []string
	for {
		data, err := os.ReadFile(logPath)
		if err == nil {
			calls = strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(calls) > 0 && strings.Contains(calls[len(calls)-1], " 85%") {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("final set-volume never ran; calls = %v", calls)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	c.Close()

	if len(calls) > 20 {
		t.Fatalf("a 200-position drag ran %d set-volume processes, want coalescing", len(calls))
	}
	for _, call := range calls {
		if !strings.HasPrefix(call, "set-volume "+defaultSink+" ") || !strings.HasSuffix(call, "%") {
			t.Fatalf("unexpected command %q", call)
		}
	}
	if last := calls[len(calls)-1]; last != "set-volume "+defaultSink+" 85%" {
		t.Fatalf("last command = %q, want the final slider value", last)
	}
}

func TestIsLevelChange(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"Event 'change' on sink #60", true},
		{"Event 'change' on server #4294967295", true},
		{"Event 'change' on sink", true},
		{"Event 'change' on source #60", true},
		{"Event 'change' on source", true},
		{"Event 'new' on sink #60", false},
		{"Event 'remove' on sink #60", false},
		{"Event 'change' on sink-input #1276", false},
		{"Event 'change' on client #1274", false},
		{"Event 'change' on card #52", false},
		{"", false},
		{"some other output", false},
	}
	for _, test := range tests {
		if got := isLevelChange(test.line); got != test.want {
			t.Errorf("isLevelChange(%q) = %v, want %v", test.line, got, test.want)
		}
	}
}

func TestShouldRefreshLevel(t *testing.T) {
	tests := []struct {
		line     string
		watching bool
		want     bool
	}{
		{"Event 'change' on sink #60", false, true},
		{"Event 'change' on server #4294967295", false, true},
		{"Event 'change' on source #60", false, false},
		{"Event 'change' on source #60", true, true},
		{"Event 'change' on source-output #60", false, false},
		{"Event 'new' on sink #60", false, false},
		{"", false, false},
	}
	for _, test := range tests {
		if got := shouldRefreshLevel(test.line, test.watching); got != test.want {
			t.Errorf("shouldRefreshLevel(%q, %v) = %v, want %v", test.line, test.watching, got, test.want)
		}
	}
}

func TestIsServerChange(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"Event 'change' on server #0", true},
		{"Event 'change' on server #4294967295", true},
		{"Event 'change' on server", true},
		// A volume adjustment only reports the node it belongs to.
		{"Event 'change' on sink #42", false},
		{"Event 'change' on source #12", false},
		{"Event 'change' on sink-input #7", false},
		{"Event 'change' on source-output #7", false},
		{"Event 'change' on client #3", false},
		{"Event 'change' on card #52", false},
		{"Event 'new' on server #0", false},
		{"Event 'change' on server-side #0", false},
		{"", false},
		{"some other output", false},
	}
	for _, test := range tests {
		if got := isServerChange(test.line); got != test.want {
			t.Errorf("isServerChange(%q) = %v, want %v", test.line, got, test.want)
		}
	}
}

func TestOnlyServerChangesRequestADeviceCheck(t *testing.T) {
	c, cancel := testClient()
	defer cancel()

	c.handleSubscriptionLine("Event 'change' on sink #42")
	if c.pendingDefaultCheck {
		t.Fatal("a sink volume change requested a device check")
	}
	if c.pendingList {
		t.Fatal("a closed card's sink volume change read the device list")
	}
	c.handleSubscriptionLine("Event 'change' on source #12")
	c.handleSubscriptionLine("Event 'change' on sink-input #7")
	if c.pendingDefaultCheck || c.pendingList {
		t.Fatal("a source or stream change requested a device check")
	}

	c.handleSubscriptionLine("Event 'change' on server #0")
	if !c.pendingDefaultCheck {
		t.Fatal("a server change did not request a device check")
	}
}

func TestServerChangeRequestsDevicesWhileTheCardIsClosed(t *testing.T) {
	c, cancel := testClient()
	defer cancel()

	c.handleSubscriptionLine("Event 'new' on sink #61")
	if c.pendingList {
		t.Fatal("a hotplug read the device list while the card was closed")
	}

	c.handleSubscriptionLine("Event 'change' on server #0")
	if !c.pendingDefaultCheck {
		t.Fatal("a server change was dropped while the card was closed")
	}
}

func TestAudioCommandEnvForcesCLocale(t *testing.T) {
	t.Setenv("LC_ALL", "de_DE.UTF-8")

	env := audioCommandEnv()
	seen := 0
	for _, entry := range env {
		if entry == "LC_ALL=C" {
			seen++
			continue
		}
		if strings.HasPrefix(entry, "LC_ALL=") {
			t.Fatalf("an inherited LC_ALL survived: %q", entry)
		}
	}
	if seen != 1 {
		t.Fatalf("LC_ALL=C appeared %d times, want exactly once", seen)
	}
}

func TestIsDefaultResolveEvent(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"Event 'new' on sink #60", true},
		{"Event 'remove' on sink #60", true},
		{"Event 'new' on source #61", true},
		{"Event 'change' on sink #60", true},
		{"Event 'change' on source #61", true},
		{"Event 'change' on card #52", true},
		{"Event 'new' on client #1274", false},
		{"Event 'change' on server #0", false},
		{"Event 'change' on sink-input #7", false},
		{"", false},
	}
	for _, test := range tests {
		if got := isDefaultResolveEvent(test.line); got != test.want {
			t.Errorf("isDefaultResolveEvent(%q) = %v, want %v", test.line, got, test.want)
		}
	}
}

func TestUnresolvedDefaultRetriesOnStructuralEvents(t *testing.T) {
	c, cancel := testClient()
	defer cancel()

	c.setDefaultResolve(SinkDevice, true)
	c.handleSubscriptionLine("Event 'new' on sink #99")
	if !c.pendingDefaultCheck {
		t.Fatal("a new sink did not retry an unresolved default")
	}

	c.pendingDefaultCheck = false
	c.handleSubscriptionLine("Event 'change' on card #3")
	if !c.pendingDefaultCheck {
		t.Fatal("a card change did not retry an unresolved default")
	}

	// Once resolved, a hotplug no longer forces a device read while the card
	// is closed.
	c.pendingDefaultCheck = false
	c.setDefaultResolve(SinkDevice, false)
	c.handleSubscriptionLine("Event 'new' on sink #99")
	if c.pendingDefaultCheck {
		t.Fatal("a resolved default still retried on a hotplug")
	}
}

func TestIsStreamChange(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"Event 'new' on sink-input #1276", true},
		{"Event 'remove' on sink-input #1276", true},
		{"Event 'change' on sink-input #1276", true},
		{"Event 'new' on sink #60", false},
		{"Event 'change' on source-output #1277", false},
		{"", false},
	}
	for _, test := range tests {
		if got := isStreamChange(test.line); got != test.want {
			t.Errorf("isStreamChange(%q) = %v, want %v", test.line, got, test.want)
		}
	}
}

func TestIsDeviceChange(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"Event 'new' on sink #60", true},
		{"Event 'remove' on sink #60", true},
		{"Event 'new' on source #61", true},
		{"Event 'remove' on source #61", true},
		{"Event 'new' on card #52", true},
		{"Event 'change' on card #52", true},
		{"Event 'change' on server #4294967295", true},
		// Streams have their own list; a stream event must not re-read devices.
		{"Event 'new' on sink-input #1276", false},
		{"Event 'remove' on source-output #1277", false},
		{"Event 'change' on sink #60", false},
		{"Event 'change' on source #61", false},
		{"Event 'change' on client #1274", false},
		{"Event 'new' on client #1274", false},
		{"", false},
	}
	for _, test := range tests {
		if got := isDeviceChange(test.line); got != test.want {
			t.Errorf("isDeviceChange(%q) = %v, want %v", test.line, got, test.want)
		}
	}
}

func TestNewWithOptionsDisableDeviceTracking(t *testing.T) {
	dir := t.TempDir()
	logPath := dir + "/calls.log"
	wpctl := "#!/bin/sh\n" +
		"printf 'wpctl %s\\n' \"$*\" >> " + logPath + "\n" +
		"case \"$1\" in\n" +
		"  get-volume) printf 'Volume: 0.42\\n' ;;\n" +
		"esac\n"
	pactl := "#!/bin/sh\n" +
		"printf 'pactl %s\\n' \"$*\" >> " + logPath + "\n" +
		"case \"$1\" in\n" +
		"  subscribe)\n" +
		"    printf \"Event 'change' on server #0\\n\"\n" +
		"    printf \"Event 'new' on sink #99\\n\"\n" +
		"    exec sleep 30\n" +
		"    ;;\n" +
		"  *) exit 1 ;;\n" +
		"esac\n"
	for name, body := range map[string]string{"pactl": pactl, "wpctl": wpctl} {
		if err := os.WriteFile(dir+"/"+name, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))

	c := NewWithOptions(Options{DisableDeviceTracking: true})
	defer c.Close()

	deadline := time.Now().Add(3 * time.Second)
	for {
		volume, muted, ok := c.Snapshot()
		if ok && volume == 42 && !muted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("snapshot never became ready: volume=%d muted=%v ok=%v", volume, muted, ok)
		}
		time.Sleep(5 * time.Millisecond)
	}

	c.StepVolume(1)
	waitForLog(t, logPath, "set-volume @DEFAULT_AUDIO_SINK@ 5%+")
	c.SetVolume(30)
	waitForLog(t, logPath, "set-volume @DEFAULT_AUDIO_SINK@ 30%")
	c.ToggleMute()
	waitForLog(t, logPath, "set-mute @DEFAULT_AUDIO_SINK@ toggle")

	c.WatchCard(true)
	c.RequestDevices()
	c.RequestStreams()
	c.requestDefaultCheck()
	c.SetDefaultDevice("usb-sink", SinkDevice)
	c.SetStreamVolume(3177, 60)
	c.handleSubscriptionLine("Event 'change' on server #0")
	c.handleSubscriptionLine("Event 'new' on sink #99")

	c.pendingMu.Lock()
	structuralPending := c.pendingDefaultCheck || c.pendingList || c.pendingStreamList ||
		len(c.pendingStreams) != 0 || c.pendingDefault != "" || c.devicesWatched
	c.pendingMu.Unlock()
	if structuralPending {
		t.Fatal("lightweight client queued structural device tracking")
	}
	select {
	case <-c.deviceWake:
		t.Fatal("lightweight client signaled the device worker")
	default:
	}

	time.Sleep(50 * time.Millisecond)
	log := readLog(t, logPath)
	for _, forbidden := range []string{"pactl list", "pactl get-default", "pactl set-default", "set-sink-input"} {
		if strings.Contains(log, forbidden) {
			t.Fatalf("lightweight client ran %q: %q", forbidden, log)
		}
	}
	if volume, muted, ok := c.Snapshot(); !ok || volume != 42 || muted {
		t.Fatalf("snapshot after actions = %d/%v/%v, want 42/false/true", volume, muted, ok)
	}

	c.Close()
	c.Close()
}
