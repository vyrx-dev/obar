package main

import (
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unsafe"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/theme"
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
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	cache := wallpaper.NewCacheAt(t.TempDir())
	thumb, err := decodeWallpaperThumbnail(context.Background(), cache, nil, menu.WallpaperNeed{
		Path: path, Size: info.Size(), ModTime: info.ModTime().UnixNano(), Width: 159, Height: 90,
	})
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

func TestWallpaperApplyGateSerialisesSharedPickerAndIPCApplies(t *testing.T) {
	gate := newWallpaperApplyGate()
	if !gate.begin() {
		t.Fatal("the interactive picker apply was refused")
	}
	if gate.begin() {
		t.Fatal("an IPC apply started while the interactive apply was in flight")
	}
	gate.finish()
	if !gate.begin() {
		t.Fatal("the IPC apply was refused after the interactive apply finished")
	}
	gate.finish()
}

func openWallpaperTestPicker(t *testing.T) *menu.Menu {
	t.Helper()
	m := menu.New(nil, nil, 1, theme.BarPlacement{}, nil, nil, nil, nil, nil)
	field := reflect.ValueOf(m).Elem().FieldByName("open")
	if !field.IsValid() || !field.CanAddr() {
		t.Fatal("menu open field is unavailable")
	}
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().SetBool(true)
	return m
}

func TestAcceptWallpaperApplyIntentRejectsStaleOrClosedPicker(t *testing.T) {
	open := openWallpaperTestPicker(t)
	other := openWallpaperTestPicker(t)
	closed := menu.New(nil, nil, 1, theme.BarPlacement{}, nil, nil, nil, nil, nil)
	matching := wallpaperApplyIntent{generation: 7, picker: open, path: "/w/a.jpg"}
	for _, tc := range []struct {
		name       string
		intent     wallpaperApplyIntent
		generation uint64
		current    *menu.Menu
		want       bool
	}{
		{"matching open picker", matching, 7, open, true},
		{"mismatched generation", matching, 8, open, false},
		{"nil intent picker", wallpaperApplyIntent{generation: 7, path: "/w/a.jpg"}, 7, open, false},
		{"nil current picker", matching, 7, nil, false},
		{"different picker pointer", matching, 7, other, false},
		{"closed picker", wallpaperApplyIntent{generation: 7, picker: closed, path: "/w/a.jpg"}, 7, closed, false},
	} {
		if got := acceptWallpaperApplyIntent(tc.intent, tc.generation, tc.current); got != tc.want {
			t.Fatalf("%s = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDrainWallpaperApplyIntentsClearsDuplicateAndObsoleteIntents(t *testing.T) {
	ch := make(chan wallpaperApplyIntent, 4)
	gate := newWallpaperApplyGate()
	if !gate.begin() {
		t.Fatal("could not start the active apply")
	}
	picker := openWallpaperTestPicker(t)
	ch <- wallpaperApplyIntent{generation: 1, picker: picker, path: "/w/a.jpg"}
	ch <- wallpaperApplyIntent{generation: 1, picker: picker, path: "/w/b.jpg"}
	ch <- wallpaperApplyIntent{generation: 0, picker: picker, path: "/w/old.jpg"}
	drainWallpaperApplyIntents(ch)
	select {
	case extra := <-ch:
		t.Fatalf("queued intent survived draining: %+v", extra)
	default:
	}
	gate.finish()
	if acceptWallpaperApplyIntent(wallpaperApplyIntent{generation: 1, picker: picker}, 2, picker) {
		t.Fatal("retired-generation intent was accepted after dismissal")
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
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("SWAYBG_LOG", logPath)

	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	manager := wallpaper.NewManager()
	defer manager.StopAll()
	out := make(chan wallpaperApplyResult, 1)
	go applyWallpaper(manager, statePath, 7, 1, []string{"eDP-1", "HDMI-A-1"}, "/w/a.jpg", "", out)
	result := <-out
	if result.err != nil {
		t.Fatal(result.err)
	}
	if result.stateErr != nil {
		t.Fatalf("state save: %v", result.stateErr)
	}
	if got := wallpaper.LoadState(statePath).Path; got != "/w/a.jpg" {
		t.Fatalf("saved state = %q, want /w/a.jpg", got)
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
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	manager := wallpaper.NewManager()
	defer manager.Close()
	out := make(chan wallpaperApplyResult, 1)
	applyWallpaper(manager, statePath, 1, 1, []string{"eDP-1", "HDMI-A-1"}, "/w/a.jpg", "", out)
	result := <-out
	if result.err == nil {
		t.Fatal("missing swaybg did not report an error")
	}
	if got := wallpaper.LoadState(statePath).Path; got != "" {
		t.Fatalf("failed apply saved state %q", got)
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
	applyWallpaper(manager, filepath.Join(t.TempDir(), "wallpaper.json"), 1, 1, []string{"eDP-1"}, "/w/same.jpg", "/w/same.jpg", out)
	result := <-out
	if result.err != nil {
		t.Fatal(result.err)
	}
	if result.changed {
		t.Fatal("re-applying the same path reported changed")
	}
}

func TestWallpaperPreviewWorkerKeepsLatestWhileBusy(t *testing.T) {
	out := make(chan wallpaperThumbResult)
	started, release := make(chan struct{}), make(chan struct{})
	worker := newWallpaperPreviewWorker(func(ctx context.Context, need menu.WallpaperNeed) (*image.NRGBA, error) {
		if need.Path == "busy" {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		return nil, ctx.Err()
	}, out)
	t.Cleanup(func() { worker.setGeneration(3) })
	worker.setGeneration(1)
	worker.request(1, menu.WallpaperNeed{Path: "busy"})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("decode never started")
	}
	for range 100 {
		worker.request(1, menu.WallpaperNeed{Path: "obsolete"})
	}
	worker.request(1, menu.WallpaperNeed{Path: "latest"})
	close(release)
	for _, want := range []string{"busy", "latest"} {
		select {
		case got := <-out:
			if got.need.Path != want {
				t.Fatalf("decoded %q, want %q", got.need.Path, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("lost %s under load", want)
		}
	}
}

func TestWallpaperPreviewWorkerCancelsInFlightOnClose(t *testing.T) {
	out := make(chan wallpaperThumbResult)
	started := make(chan struct{})
	worker := newWallpaperPreviewWorker(func(ctx context.Context, need menu.WallpaperNeed) (*image.NRGBA, error) {
		if need.Path == "old" {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return nil, os.ErrInvalid
	}, out)
	t.Cleanup(func() { worker.setGeneration(3) })
	worker.setGeneration(1)
	worker.request(1, menu.WallpaperNeed{Path: "old"})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("decode never started")
	}
	worker.setGeneration(2)
	worker.request(2, menu.WallpaperNeed{Path: "new"})
	select {
	case got := <-out:
		if got.generation != 2 || got.need.Path != "new" || got.err != os.ErrInvalid {
			t.Fatalf("unexpected result %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("closed generation blocked next open")
	}
}

func TestWallpaperDecodeUsesOneNativeJPEGAcrossScales(t *testing.T) {
	path := writeTestWallpaper(t, t.TempDir(), "sample.png")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cache := wallpaper.NewCacheAt(dir)
	for _, scale := range []int32{2, 1} {
		need := menu.WallpaperNeed{
			Path: path, Size: info.Size(), ModTime: info.ModTime().UnixNano(),
			Width: theme.WallpaperPreviewWidth * scale, Height: theme.WallpaperPreviewHeight * scale,
		}
		img, err := decodeWallpaperThumbnail(context.Background(), cache, nil, need)
		if err != nil || img == nil || img.Bounds() != image.Rect(0, 0, int(need.Width), int(need.Height)) {
			t.Fatalf("scale %d failed to decode at physical size: %v", scale, err)
		}
		cache.ClearMemory()
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || filepath.Ext(entries[0].Name()) != ".jpg" {
		t.Fatalf("disk entries %v, err %v", entries, err)
	}
	file, err := os.Open(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	cfg, err := jpeg.DecodeConfig(file)
	if err != nil || cfg.Width != wallpaper.WarmWidth || cfg.Height != wallpaper.WarmHeight {
		t.Fatalf("canonical JPEG %+v, err %v", cfg, err)
	}
}

func TestWallpaperSettledCloseLeavesReopenedScanIntact(t *testing.T) {
	var closing closingWallpaperPickers
	b, old := new(bar.Bar), new(menu.Menu)
	settled := closing.onSettled(b, old)
	closing.add(b, old)

	// The main loop is busy while the old picker slides out. Both a stale
	// result and all pages from the new open are waiting when it settles.
	scans := make(chan wallpaperScanResult, 8)
	scans <- wallpaperScanResult{generation: 1, done: true}
	dir := t.TempDir()
	for i := 0; i <= wallpaperScanPageSize; i++ {
		writeTestWallpaper(t, dir, string(rune('a'+i))+".png")
	}
	deliverWallpaperScan(context.Background(), []string{dir}, 3, scans)
	settled()
	if len(closing.take(b)) != 0 {
		t.Fatal("old picker still registered")
	}
	close(scans)
	var pages, files int
	done := false
	for result := range scans {
		if result.generation != 3 {
			continue
		}
		if done || result.err != nil {
			t.Fatalf("unexpected scan result %+v", result)
		}
		if result.done {
			done = true
			continue
		}
		pages++
		files += len(result.files)
	}
	if !done || pages != 2 || files != wallpaperScanPageSize+1 {
		t.Fatalf("new scan delivered %d pages, %d files, done=%v", pages, files, done)
	}
}

func TestWallpaperPreviewWorkerCancelWhileDelivering(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out := make(chan wallpaperThumbResult)
		var decoded []string
		worker := newWallpaperPreviewWorker(func(_ context.Context, need menu.WallpaperNeed) (*image.NRGBA, error) {
			decoded = append(decoded, need.Path)
			return image.NewNRGBA(image.Rect(0, 0, 1, 1)), nil
		}, out)
		worker.setGeneration(1)
		worker.request(1, menu.WallpaperNeed{Path: "old"})
		// With no receiver, the worker is durably blocked after decode.
		synctest.Wait()
		if len(decoded) != 1 || !worker.running {
			t.Fatal("old result did not block on delivery")
		}
		worker.setGeneration(2)
		worker.request(2, menu.WallpaperNeed{Path: "new"})
		synctest.Wait()
		if len(decoded) != 2 || decoded[1] != "new" {
			t.Fatalf("old delivery blocked next decode: %v", decoded)
		}
		if got := <-out; got.generation != 2 || got.need.Path != "new" {
			t.Fatalf("unexpected delivery %+v", got)
		}
		worker.setGeneration(3)
	})
}

func TestWallpaperPreviewWorkerDropsStaleSequenceRequests(t *testing.T) {
	out := make(chan wallpaperThumbResult, 4)
	started, release := make(chan struct{}), make(chan struct{})
	worker := newWallpaperPreviewWorker(func(ctx context.Context, need menu.WallpaperNeed) (*image.NRGBA, error) {
		if need.Path == "old" {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return nil, nil
	}, out)
	t.Cleanup(func() { worker.setGeneration(9) })
	worker.setGeneration(1)
	worker.request(1, menu.WallpaperNeed{Path: "old", Seq: 1})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("old decode never started")
	}
	worker.request(1, menu.WallpaperNeed{Path: "new", Seq: 3})
	worker.request(1, menu.WallpaperNeed{Path: "stale", Seq: 2})
	close(release)
	var got []string
	for range 2 {
		select {
		case result := <-out:
			got = append(got, result.need.Path)
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for sequenced results")
		}
	}
	if len(got) != 2 || got[0] != "old" || got[1] != "new" {
		t.Fatalf("sequenced results = %v, want old then new (stale seq dropped)", got)
	}
	select {
	case result := <-out:
		t.Fatalf("unexpected extra result %+v", result)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestWallpaperDecodeRejectsModifiedSource(t *testing.T) {
	dir := t.TempDir()
	path := writeTestWallpaper(t, dir, "sample.png")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	cache := wallpaper.NewCacheAt(t.TempDir())
	need := menu.WallpaperNeed{
		Path: path, Size: info.Size(), ModTime: info.ModTime().UnixNano(),
		Width: 160, Height: 90,
	}
	if _, err := decodeWallpaperThumbnail(context.Background(), cache, nil, need); err != nil {
		t.Fatalf("valid decode: %v", err)
	}
	if err := os.WriteFile(path, append([]byte("changed"), mustReadFile(t, path)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, time.Now().Add(time.Hour), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	img, err := decodeWallpaperThumbnail(context.Background(), cache, nil, need)
	if err == nil || img != nil {
		t.Fatalf("modified source decoded with stale metadata: img=%v err=%v", img, err)
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestWallpaperApplyTrackerOrdersCompletionsAndDirtyReopen(t *testing.T) {
	tracker := newWallpaperApplyTracker("/disk/initial.jpg")
	first := tracker.nextSeq()
	second := tracker.nextSeq()
	if first >= second {
		t.Fatalf("sequences not monotonic: %d >= %d", first, second)
	}
	if !tracker.complete(second, "/newer.jpg", nil) {
		t.Fatal("newer completion rejected")
	}
	if tracker.complete(first, "/older.jpg", nil) {
		t.Fatal("older completion overwrote a newer applied path")
	}
	if tracker.path != "/newer.jpg" {
		t.Fatalf("applied path = %q, want /newer.jpg", tracker.path)
	}
	if got := tracker.resolvedOpenPath("/disk/stale.jpg"); got != "/disk/stale.jpg" {
		t.Fatalf("clean reopen = %q, want fresh disk path", got)
	}

	// A save failure keeps the in-memory newest path authoritative over a
	// stale state file when the picker reopens, and a late older completion
	// cannot replace it.
	tracker = newWallpaperApplyTracker("/disk/old.jpg")
	older := tracker.nextSeq()
	newer := tracker.nextSeq()
	if !tracker.complete(newer, "/memory/new.jpg", os.ErrPermission) {
		t.Fatal("failed-save completion rejected")
	}
	if tracker.complete(older, "/memory/older.jpg", nil) {
		t.Fatal("stale completion overwrote dirty newer state")
	}
	if got := tracker.resolvedOpenPath("/disk/stale.jpg"); got != "/memory/new.jpg" {
		t.Fatalf("dirty reopen = %q, want in-memory /memory/new.jpg", got)
	}
}
