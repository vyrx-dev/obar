package audio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const streamsFixture = `[
  {"index":3177,"mute":false,
   "properties":{"application.name":"Brave","application.process.binary":"brave","media.name":"Playback","application.icon_name":"brave-browser"},
   "volume":{"front-left":{"value":65536},"front-right":{"value":65536}}},
  {"index":3178,"mute":true,
   "properties":{"application.name":"mpv","application.process.binary":"mpv","media.name":"A very long track title that should ellipsise"},
   "volume":{"mono":{"value":32768}}},
  {"index":3179,"mute":false,
   "properties":{"application.name":"EasyEffects","application.process.binary":"easyeffects"},"volume":{}},
  {"index":3180,"mute":false,
   "properties":{"application.name":"Filter","node.link-group":"effects"},"volume":{}},
  {"index":3181,"mute":false,
   "properties":{"media.name":"no application name"},"volume":{}},
  {"index":3177,"mute":false,
   "properties":{"application.name":"Duplicate"},"volume":{}}
]`

func TestParseStreamsFiltersAndAverages(t *testing.T) {
	streams, err := parseStreams([]byte(streamsFixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(streams) != 2 {
		t.Fatalf("streams = %+v, want two application streams", streams)
	}
	brave := streams[0]
	if brave.Index != 3177 || brave.Name != "Brave" || brave.MediaName != "Playback" ||
		brave.IconName != "brave-browser" || brave.Binary != "brave" ||
		brave.Volume != 100 || brave.Muted {
		t.Fatalf("brave stream = %+v", brave)
	}
	mpv := streams[1]
	if mpv.Index != 3178 || mpv.Name != "mpv" || !mpv.Muted || mpv.Volume != 50 {
		t.Fatalf("mpv stream = %+v", mpv)
	}
}

func TestParseStreamsEmptyAndBroken(t *testing.T) {
	streams, err := parseStreams([]byte(`[]`))
	if err != nil || len(streams) != 0 {
		t.Fatalf("empty streams = %+v / %v", streams, err)
	}
	if _, err := parseStreams([]byte(`{`)); err == nil {
		t.Fatal("broken stream JSON must fail")
	}
}

func TestListStreamsDropsRemovedRows(t *testing.T) {
	logPath, _ := fakeAudioPath(t)
	c, cancel := testClient()
	defer cancel()

	c.listStreams()
	list := c.StreamSnapshot()
	if !list.OK || !list.Attempted || len(list.Streams) != 2 {
		t.Fatalf("stream list = %+v", list)
	}

	inputs := filepath.Join(filepath.Dir(logPath), "sink-inputs.json")
	if err := os.WriteFile(inputs, []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	c.listStreams()
	if list := c.StreamSnapshot(); len(list.Streams) != 0 || !list.OK {
		t.Fatalf("after removal = %+v", list)
	}
}

func TestStreamWorkerActions(t *testing.T) {
	logPath, _ := fakeAudioPath(t)
	c, cancel := testClient()
	defer cancel()
	c.startWorkers()

	c.SetStreamVolume(3177, 60)
	waitForLog(t, logPath, "set-sink-input-volume 3177 60%")
	c.SetStreamMute(3177, true)
	waitForLog(t, logPath, "set-sink-input-mute 3177 1")
	cancel()
	c.Close()
}

func TestStreamWorkerCoalescesBurst(t *testing.T) {
	logPath, _ := fakeAudioPath(t)
	c, cancel := testClient()
	defer cancel()
	c.startWorkers()

	for percent := 0; percent <= 100; percent++ {
		c.SetStreamVolume(3177, percent%101)
	}
	c.SetStreamVolume(3177, 85)
	waitForLog(t, logPath, "set-sink-input-volume 3177 85%")

	lines := strings.Split(strings.TrimSpace(readLog(t, logPath)), "\n")
	volumeCalls := 0
	for _, line := range lines {
		if strings.HasPrefix(line, "set-sink-input-volume 3177 ") {
			volumeCalls++
		}
	}
	if volumeCalls > 20 {
		t.Fatalf("a 100-position drag ran %d stream volume commands", volumeCalls)
	}
	cancel()
	c.Close()
}

func TestStepStreamVolumeUsesTheCachedLevel(t *testing.T) {
	logPath, _ := fakeAudioPath(t)
	c, cancel := testClient()
	defer cancel()
	c.startWorkers()

	c.listStreams()
	c.StepStreamVolume(3177, -1)
	waitForLog(t, logPath, "set-sink-input-volume 3177 95%")
	cancel()
	c.Close()
}

func TestStreamSnapshotBeforeFirstRead(t *testing.T) {
	c, cancel := testClient()
	defer cancel()
	list := c.StreamSnapshot()
	if list.OK || list.Attempted || len(list.Streams) != 0 {
		t.Fatalf("initial stream snapshot = %+v", list)
	}
}

func TestStepStreamVolumeIgnoresUnknownIndex(t *testing.T) {
	c, cancel := testClient()
	defer cancel()
	c.pendingStreams = make(map[int]pendingStreamAction)
	c.StepStreamVolume(999, 1)
	if len(c.pendingStreams) != 0 {
		t.Fatalf("an unknown stream queued %+v", c.pendingStreams)
	}
}
