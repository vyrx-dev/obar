package main

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/wallpaper"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestWallpaperPickerOpensOnlyOnEmptyBackgroundMiddlePress(t *testing.T) {
	if !wallpaperPickerPress(wl.BtnMiddle, true) {
		t.Fatal("middle press on empty background did not open the picker")
	}
	for _, test := range []struct {
		name  string
		btn   uint32
		empty bool
	}{
		{"left empty", wl.BtnLeft, true},
		{"right empty", wl.BtnRight, true},
		{"middle module", wl.BtnMiddle, false},
	} {
		if wallpaperPickerPress(test.btn, test.empty) {
			t.Fatalf("%s opened the picker", test.name)
		}
	}
	// The other empty-background gestures keep their own buttons.
	if !layoutEditorPress(wl.BtnRight, true) {
		t.Fatal("the right-click editor stopped working")
	}
	if layoutEditorPress(wl.BtnMiddle, true) {
		t.Fatal("the middle press opened the editor")
	}
}

func TestOnlyDismissedCardConsumesTheWallpaperPress(t *testing.T) {
	if !onlyDismissedCard(false, false, false, false, false, false, false, false, false, true) {
		t.Fatal("the open picker did not consume the dismissing press")
	}
}

func writeTestWallpaper(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for y := 0; y < 36; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 0x40, A: 0xff})
		}
	}
	if err := png.Encode(file, img); err != nil {
		file.Close()
		t.Fatalf("encode %s: %v", name, err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close %s: %v", name, err)
	}
	return path
}

func TestScanWallpapersReportsPagesThenDone(t *testing.T) {
	dir := t.TempDir()
	writeTestWallpaper(t, dir, "b.png")
	writeTestWallpaper(t, dir, "a.png")
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}

	var pages [][]wallpaper.File
	done := false
	scanWallpapers(context.Background(), []string{dir}, 7, func(result wallpaperScanResult) bool {
		if result.generation != 7 {
			t.Fatalf("generation = %d, want 7", result.generation)
		}
		if result.done {
			done = true
			return true
		}
		pages = append(pages, result.files)
		return true
	})
	if !done {
		t.Fatal("the scan never reported a done result")
	}
	if len(pages) != 1 || len(pages[0]) != 2 {
		t.Fatalf("pages = %+v, want one page of two images", pages)
	}
	if pages[0][0].Name != "a.png" || pages[0][1].Name != "b.png" {
		t.Fatalf("page order = %q,%q, want a.png then b.png", pages[0][0].Name, pages[0][1].Name)
	}
}

func TestScanWallpapersStopsWhenTheCardCloses(t *testing.T) {
	dir := t.TempDir()
	writeTestWallpaper(t, dir, "a.png")
	writeTestWallpaper(t, dir, "b.png")
	emitted := 0
	scanWallpapers(context.Background(), []string{dir}, 1, func(wallpaperScanResult) bool {
		emitted++
		return false
	})
	if emitted != 1 {
		t.Fatalf("emitted %d results after emit returned false, want 1", emitted)
	}
}

func TestLoadWallpaperThumbnailUsesTheAskedSize(t *testing.T) {
	dir := t.TempDir()
	path := writeTestWallpaper(t, dir, "wide.png")
	cache := wallpaper.NewCacheAt(t.TempDir())
	thumb, err := decodeWallpaperThumbnail(context.Background(), cache, nil, menu.WallpaperNeed{Path: path, Width: 159, Height: 90})
	if err != nil {
		t.Fatalf("thumbnail = %v", err)
	}
	if thumb == nil {
		t.Fatal("thumbnail is nil")
	}
	if bounds := thumb.Bounds(); bounds.Dx() != 159 || bounds.Dy() != 90 {
		t.Fatalf("thumbnail = %dx%d, want 159x90", bounds.Dx(), bounds.Dy())
	}
}

func TestWallpaperPreviewWorkerDropsSupersededGenerations(t *testing.T) {
	out := make(chan wallpaperThumbResult, 4)
	worker := newWallpaperPreviewWorker(func(context.Context, menu.WallpaperNeed) (*image.NRGBA, error) {
		return nil, nil
	}, out)
	worker.setGeneration(1)
	worker.request(1, menu.WallpaperNeed{Path: "a"})
	select {
	case <-out:
	case <-time.After(2 * time.Second):
		t.Fatal("the current generation was not decoded")
	}

	worker.setGeneration(2)
	worker.request(1, menu.WallpaperNeed{Path: "stale"})
	select {
	case result := <-out:
		t.Fatalf("a stale generation produced %+v", result)
	case <-time.After(100 * time.Millisecond):
	}
	worker.request(2, menu.WallpaperNeed{Path: "fresh"})
	select {
	case result := <-out:
		if result.need.Path != "fresh" {
			t.Fatalf("worker returned %q, want fresh", result.need.Path)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the fresh generation was not decoded")
	}
}

func TestWallpaperApplyGateSerialisesOneOperation(t *testing.T) {
	gate := newWallpaperApplyGate()
	if !gate.begin() {
		t.Fatal("the first apply was refused")
	}
	if gate.begin() {
		t.Fatal("a second apply started while the first was in flight")
	}
	gate.finish()
	if !gate.begin() {
		t.Fatal("the gate stayed blocked after the apply finished")
	}
}

func TestWallpaperApplyStartsEveryOutput(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "calls.log")
	sleepPath, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"$SWAYBG_LOG\"\n" +
		"exec " + sleepPath + " 5\n"
	if err := os.WriteFile(filepath.Join(dir, "swaybg"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("SWAYBG_LOG", logPath)

	manager := wallpaper.NewManager()
	defer manager.Close()
	out := make(chan wallpaperApplyResult, 1)
	go applyWallpaper(manager, 7, []string{"eDP-1", "HDMI-A-1"}, "/w/a.jpg", "", out)
	result := <-out
	if result.err != nil {
		t.Fatal(result.err)
	}
	if len(result.outputs) != 2 {
		t.Fatalf("outputs = %v, want both", result.outputs)
	}
	if !result.changed {
		t.Fatal("a different wallpaper path did not report changed")
	}
	var lines []string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(logPath)
		if err == nil {
			lines = strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) >= 2 {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(lines) != 2 {
		t.Fatalf("swaybg calls = %q, want two", lines)
	}
	for _, want := range []string{"-o eDP-1 -i /w/a.jpg -m fill", "-o HDMI-A-1 -i /w/a.jpg -m fill"} {
		found := false
		for _, line := range lines {
			if strings.Contains(line, want) {
				found = true
			}
		}
		if !found {
			t.Fatalf("swaybg calls %q missing %q", lines, want)
		}
	}
}

func TestWallpaperApplyReportsAMissingChild(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	manager := wallpaper.NewManager()
	defer manager.Close()
	out := make(chan wallpaperApplyResult, 1)
	applyWallpaper(manager, 1, []string{"eDP-1", "HDMI-A-1"}, "/w/a.jpg", "", out)
	result := <-out
	if result.err == nil {
		t.Fatal("missing swaybg did not report an error")
	}
}

func TestWallpaperMenuCardsKeepScanOrder(t *testing.T) {
	files := []wallpaper.File{
		{Path: "/w/b.jpg", Name: "b.jpg"},
		{Path: "/w/a.jpg", Name: "a.jpg"},
	}
	cards := wallpaperMenuCards(files)
	if len(cards) != 2 || cards[0].Path != "/w/b.jpg" || cards[1].Name != "a.jpg" {
		t.Fatalf("cards = %+v, want the scan order", cards)
	}
}

func TestWallpaperNotificationChangeFailureAndReplacement(t *testing.T) {
	type posted struct {
		replaces uint32
		content  notify.Content
	}
	var calls []posted
	nextID := uint32(20)
	notifier := localNotifier{
		add: func(replaces uint32, content notify.Content, _ time.Time) uint32 {
			calls = append(calls, posted{replaces: replaces, content: content})
			nextID++
			return nextID
		},
		sync: func() {},
	}

	// Re-selecting the current wallpaper is a successful apply with no change.
	if id, ok := notifyWallpaperChange(notifier, 0, "/wallpapers/city.jpg", false, nil); ok || id != 0 {
		t.Fatalf("unchanged wallpaper notification = %d/%v", id, ok)
	}
	if id, ok := notifyWallpaperChange(notifier, 0, "", true, nil); ok || id != 0 {
		t.Fatalf("empty wallpaper notification = %d/%v", id, ok)
	}
	if id, ok := notifyWallpaperChange(notifier, 0, "/wallpapers/fail.jpg", true, assertWallpaperError("apply failed")); ok || id != 0 {
		t.Fatalf("failed wallpaper notification = %d/%v", id, ok)
	}
	if len(calls) != 0 {
		t.Fatalf("no-op/failure posted notifications: %+v", calls)
	}

	id, ok := notifyWallpaperChange(notifier, 0, "/wallpapers/city.jpg", true, nil)
	if !ok || id != 21 || len(calls) != 1 {
		t.Fatalf("success notification = %d/%v calls=%d", id, ok, len(calls))
	}
	content := calls[0].content
	if content.AppName != "OBAR" || content.Summary != "Wallpaper applied" ||
		len(content.Body) != 1 || content.Body[0] != "city.jpg" ||
		content.Urgency != notify.UrgencyNormal || content.ExpireTimeout != 3000 {
		t.Fatalf("wallpaper notification content = %+v", content)
	}

	id, ok = notifyWallpaperChange(notifier, id, "/wallpapers/forest.jpg", true, nil)
	if !ok || len(calls) != 2 || calls[1].replaces != 21 || calls[1].content.Body[0] != "forest.jpg" {
		t.Fatalf("replacement notification = %d/%v calls=%+v", id, ok, calls)
	}
}

type assertWallpaperError string

func (e assertWallpaperError) Error() string { return string(e) }

func TestWallpaperRestoreDoesNotPostNotification(t *testing.T) {
	root := t.TempDir()
	path := writeTestWallpaper(t, root, "restore.png")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: path}); err != nil {
		t.Fatal(err)
	}
	manager := &fakeWallpaperApplier{}
	posted := 0
	notifier := localNotifier{
		add: func(uint32, notify.Content, time.Time) uint32 {
			posted++
			return 1
		},
		sync: func() {},
	}

	restoreWallpaper(manager, []string{root}, statePath, []string{"eDP-1"}, func(string, ...any) {})
	if len(manager.calls) != 1 {
		t.Fatalf("restore applied %d times, want 1", len(manager.calls))
	}
	// The restore path is a refresh, not a user change: its completion reports
	// changed=false and must not post.
	if _, ok := notifyWallpaperChange(notifier, 0, path, false, nil); ok {
		t.Fatal("startup restore completion posted a notification")
	}
	if posted != 0 {
		t.Fatalf("startup restore posted %d notifications", posted)
	}
}

func TestWallpaperCommandSuccessPostsAfterApply(t *testing.T) {
	root := t.TempDir()
	path := writeTestWallpaper(t, root, "command.png")
	statePath := filepath.Join(t.TempDir(), "state.json")
	manager := &fakeWallpaperApplier{}
	previous := wallpaper.LoadState(statePath).Path
	chosen, err := runWallpaperChange(manager, []string{root}, statePath, []string{"eDP-1"}, "set", "0")
	if err != nil {
		t.Fatal(err)
	}
	if chosen != path || len(manager.calls) != 1 {
		t.Fatalf("command apply = %q calls=%d, want %q/1", chosen, len(manager.calls), path)
	}

	posted := 0
	lastBody := ""
	notifier := localNotifier{
		add: func(replaces uint32, content notify.Content, _ time.Time) uint32 {
			posted++
			lastBody = content.Body[0]
			return 1
		},
		sync: func() {},
	}
	if _, ok := notifyWallpaperChange(notifier, 0, chosen, chosen != previous, nil); !ok || posted != 1 || lastBody != "command.png" {
		t.Fatalf("command success notification ok=%v posted=%d body=%q", ok, posted, lastBody)
	}

	// Selecting the same wallpaper again is a no-op notification.
	previous = chosen
	chosen, err = runWallpaperChange(manager, []string{root}, statePath, []string{"eDP-1"}, "set", "0")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := notifyWallpaperChange(notifier, 1, chosen, chosen != previous, nil); ok || posted != 1 {
		t.Fatalf("command no-op posted a notification: ok=%v posted=%d", ok, posted)
	}

	if _, ok := notifyWallpaperChange(notifier, 1, chosen, true, assertWallpaperError("failed")); ok || posted != 1 {
		t.Fatalf("command failure posted a notification: posted=%d", posted)
	}
}

func TestWallpaperApplyReportsUnchangedPath(t *testing.T) {
	manager := &fakeWallpaperApplier{}
	out := make(chan wallpaperApplyResult, 1)
	applyWallpaper(manager, 1, []string{"eDP-1"}, "/w/same.jpg", "/w/same.jpg", out)
	result := <-out
	if result.err != nil {
		t.Fatal(result.err)
	}
	if result.changed {
		t.Fatal("re-applying the same path reported changed")
	}
}
