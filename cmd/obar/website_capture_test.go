//go:build websitecapture

package main

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/osd"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/websitecapture"
)

const websiteCaptureScale int32 = websitecapture.CaptureScale

// websiteVolumeSink is a deterministic volume card fixture with no commands.
type websiteVolumeSink struct {
	percent       int
	muted         bool
	ok            bool
	sourcePercent int
	sourceMuted   bool
	sourceOK      bool
	devices       audio.Devices
	streams       audio.StreamList
}

func (f *websiteVolumeSink) Snapshot() (int, bool, bool) { return f.percent, f.muted, f.ok }
func (f *websiteVolumeSink) SourceSnapshot() (int, bool, bool) {
	return f.sourcePercent, f.sourceMuted, f.sourceOK
}
func (f *websiteVolumeSink) DeviceSnapshot() audio.Devices             { return f.devices }
func (f *websiteVolumeSink) StreamSnapshot() audio.StreamList          { return f.streams }
func (f *websiteVolumeSink) SetVolume(int)                             {}
func (f *websiteVolumeSink) StepVolume(int)                            {}
func (f *websiteVolumeSink) ToggleMute()                               {}
func (f *websiteVolumeSink) SetSourceVolume(int)                       {}
func (f *websiteVolumeSink) StepSourceVolume(int)                      {}
func (f *websiteVolumeSink) ToggleSourceMute()                         {}
func (f *websiteVolumeSink) SetStreamVolume(int, int)                  {}
func (f *websiteVolumeSink) StepStreamVolume(int, int)                 {}
func (f *websiteVolumeSink) SetStreamMute(int, bool)                   {}
func (f *websiteVolumeSink) SetDefaultDevice(string, audio.DeviceKind) {}

type websiteMediaControl struct {
	track mpris.NowPlaying
}

func (m websiteMediaControl) NowPlaying() (mpris.NowPlaying, bool) { return m.track, true }
func (m websiteMediaControl) Position() (time.Duration, bool)      { return 0, false }
func (m websiteMediaControl) PlayPause() error                     { return nil }
func (m websiteMediaControl) Previous() error                      { return nil }
func (m websiteMediaControl) Next() error                          { return nil }
func (m websiteMediaControl) SetPosition(string, time.Duration) error {
	return nil
}
func (m websiteMediaControl) Seek(time.Duration) error { return nil }

// websiteNightDriveArt builds the original opaque square cover for the
// fictional track at the physical art size.
func websiteNightDriveArt(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	stops := []struct {
		pos float64
		c   [3]float64
	}{
		{0.00, [3]float64{7, 11, 32}},
		{0.32, [3]float64{22, 25, 68}},
		{0.52, [3]float64{71, 48, 111}},
		{0.63, [3]float64{178, 94, 111}},
		{0.70, [3]float64{235, 147, 109}},
		{1.00, [3]float64{10, 12, 28}},
	}
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	blend := func(dst *[3]float64, src [3]float64, amount float64) {
		amount = clamp(amount)
		for i := range dst {
			dst[i] += (src[i] - dst[i]) * amount
		}
	}
	for y := 0; y < size; y++ {
		v := (float64(y) + 0.5) / float64(size)
		for x := 0; x < size; x++ {
			u := (float64(x) + 0.5) / float64(size)
			idx := 0
			for idx+2 < len(stops) && v > stops[idx+1].pos {
				idx++
			}
			a, b := stops[idx], stops[idx+1]
			t := clamp((v - a.pos) / (b.pos - a.pos))
			col := [3]float64{
				a.c[0] + (b.c[0]-a.c[0])*t,
				a.c[1] + (b.c[1]-a.c[1])*t,
				a.c[2] + (b.c[2]-a.c[2])*t,
			}
			if v < 0.54 {
				h := uint32(x+1)*374761393 + uint32(y+1)*668265263
				h = (h ^ (h >> 13)) * 1274126177
				if h%197 == 0 {
					bright := 0.35 + float64((h>>8)&255)/255*0.55
					blend(&col, [3]float64{255, 244, 220}, bright*(1-v/0.58))
				}
			}
			dx, dy := u-0.68, v-0.45
			d := math.Hypot(dx, dy)
			if v < 0.66 {
				glow := math.Exp(-d*10.5) * 0.42
				blend(&col, [3]float64{255, 188, 132}, glow)
				disc := clamp((0.088 - d) * float64(size) * 0.8)
				blend(&col, [3]float64{255, 231, 194}, disc)
			}
			ridge1 := 0.565 + 0.034*math.Sin(u*6.2+0.6) + 0.017*math.Sin(u*15.3+2.1)
			if v > ridge1-0.003 {
				blend(&col, [3]float64{38, 28, 67}, clamp((v-ridge1+0.003)/0.006))
			}
			ridge2 := 0.632 + 0.025*math.Sin(u*4.6+2.4) + 0.014*math.Sin(u*12.7+0.4)
			if v > ridge2-0.003 {
				blend(&col, [3]float64{17, 15, 39}, clamp((v-ridge2+0.003)/0.006))
			}
			const roadTop = 0.64
			if v > roadTop {
				road := (v - roadTop) / (1 - roadTop)
				half := 0.045 + road*0.335
				off := math.Abs(u - 0.5)
				roadCover := clamp((half-off)/0.0035 + 0.5)
				if roadCover > 0 {
					shade := 15 + 6*road + 4*math.Exp(-off*10)
					blend(&col, [3]float64{shade, shade + 1, shade + 13}, roadCover)
				}
				if road > 0.10 {
					edgeDist := math.Abs(off - half*0.86)
					edgeW := 0.0022 + 0.0030*road
					blend(&col, [3]float64{190, 156, 108}, clamp((edgeW-edgeDist)/(edgeW*0.75))*0.72)
				}
				if road > 0.035 && off < 0.003+0.013*road {
					phase := road * 7.2
					if phase-math.Floor(phase) < 0.58 {
						blend(&col, [3]float64{248, 207, 131}, clamp(0.88))
					}
				}
			}
			off := y*img.Stride + x*4
			img.Pix[off+0] = uint8(clamp(col[0]/255)*255 + 0.5)
			img.Pix[off+1] = uint8(clamp(col[1]/255)*255 + 0.5)
			img.Pix[off+2] = uint8(clamp(col[2]/255)*255 + 0.5)
			img.Pix[off+3] = 0xff
		}
	}
	return img
}

func websiteBatteryCard(faces *render.FaceSet) *menu.WebsiteCard {
	threshold := battery.ChargeThreshold{
		Supported:     true,
		Enabled:       true,
		End:           80,
		UPowerEnd:     80,
		UPowerMethod:  true,
		WritableSysfs: true,
		SysfsPath:     "/sys/class/power_supply/BAT0/charge_control_end_threshold",
	}
	items := batteryMenuItems(
		[]string{"power-saver", "balanced", "performance"},
		"balanced", 78, 2, true, threshold, "",
	)
	return menu.RenderWebsiteCard(theme.BatteryMenuWidth, theme.MenuMaxCardHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), menu.Header{}, items, func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxInset(theme.MenuTextIndent)
			m.SetBoxFill(theme.MenuBoxFill)
		})
}

func websiteWifiCard(faces *render.FaceSet) *menu.WebsiteCard {
	snapshot := network.WiFiSnapshot{
		Ready:   true,
		Enabled: true,
		Device:  true,
		Current: "Maple-5G",
		Networks: []network.WiFiNetwork{
			{
				SSID: "Maple-5G", Strength: 82, Security: "wpa3", Known: true, Active: true,
				Frequency: 5180, IP: "192.0.2.42",
				APPath: "/ap/maple5", SavedPath: "/profile/maple5",
			},
			{
				SSID: "Maple-2.4", Strength: 64, Security: "wpa2", Known: true,
				Frequency: 2412, APPath: "/ap/maple24", SavedPath: "/profile/maple24",
			},
			{
				SSID: "Cafe Lumen", Strength: 48, Security: "open",
				Frequency: 2412, APPath: "/ap/cafe-lumen",
			},
			{
				SSID: "Printer-3F", Strength: 37, Security: "wpa2",
				Frequency: 2412, APPath: "/ap/printer-3f",
			},
			{
				SSID: "Studio-5G", Strength: 24, Security: "wpa2",
				Frequency: 5180, APPath: "/ap/studio-5g",
			},
		},
	}
	header, items := wifiMenuItems(snapshot)
	return menu.RenderWebsiteCard(theme.WifiMenuWidth, theme.WifiMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), header, items, func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
		})
}

func websiteVolumeCard(faces *render.FaceSet) *menu.WebsiteCard {
	fixture := &websiteVolumeSink{
		percent:       60,
		ok:            true,
		sourcePercent: 40,
		sourceOK:      true,
		devices: audio.Devices{
			OK:            true,
			Attempted:     true,
			DefaultSink:   "pci-sink",
			DefaultSource: "usb-mic",
			Outputs: []audio.Device{
				{Name: "usb-sink", Label: "USB Headphones", Detail: "USB", IconName: "audio-card-analog", Bus: "usb", Kind: audio.SinkDevice},
				{Name: "pci-sink", Label: "Studio Monitors", Detail: "Speakers", IconName: "audio-card-analog", Bus: "pci", Kind: audio.SinkDevice, Default: true},
			},
			Inputs: []audio.Device{
				{Name: "usb-mic", Label: "Desk Microphone", Detail: "USB", IconName: "audio-card-analog", Bus: "usb", Kind: audio.SourceDevice, Default: true},
				{Name: "pci-mic", Label: "Built-in Microphone", Detail: "Microphone", IconName: "audio-card-analog", Bus: "pci", Kind: audio.SourceDevice},
			},
		},
		streams: audio.StreamList{OK: true, Attempted: true, Streams: []audio.Stream{
			{Index: 3177, Name: "Aster", MediaName: "Night Drive", IconName: "audio-card", Volume: 74},
			{Index: 3201, Name: "Field Notes", MediaName: "Playback", IconName: "audio-card", Volume: 28},
		}},
	}
	card := volumeCard{audio: fixture}
	header, items := card.build(volumeMainPage, theme.BarTop, websiteCaptureScale, faces)
	return menu.RenderWebsiteCard(theme.VolumeMenuWidth, theme.VolumeMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), header, items, func(m *menu.Menu) {
			m.SetIconColumn(theme.VolumeIconColumn)
		})
}

func websiteMediaCard(faces *render.FaceSet) *menu.WebsiteCard {
	track := mpris.NowPlaying{
		Title:   bar.WebsiteMediaTitle,
		Artists: []string{bar.WebsiteMediaArtist},
		Album:   "After Hours",
		ArtURL:  "file:///nonexistent/night-drive.png",
		TrackID: "/org/mpris/MediaPlayer2/Track/7",
		Length:  3*time.Minute + 42*time.Second,
		Playing: true,
	}
	now := websitecapture.SessionTime()
	position := mediaPosition{
		position:  1*time.Minute + 47*time.Second,
		length:    track.Length,
		sampledAt: now,
		playing:   true,
		known:     true,
	}
	art := websiteNightDriveArt(int(theme.MediaArtSize * websiteCaptureScale))
	header, items := mediaCard{media: websiteMediaControl{track: track}}.build(position, theme.BarTop, art, now)
	return menu.RenderWebsiteCard(theme.MediaMenuWidth, theme.MenuMaxCardHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionCenter), header, items, func(m *menu.Menu) {
			m.SetBackground(theme.BarBackground)
		})
}

func websiteLayoutCard(faces *render.FaceSet) *menu.WebsiteCard {
	entries := layoutEntriesFromModules(settings.DefaultModules())
	return menu.RenderWebsiteLayout(websiteCaptureScale, faces, entries)
}

func websiteNotifications(faces *render.FaceSet, now time.Time) *notify.WebsiteStrip {
	toasts := []notify.Toast{
		{
			ID:      2,
			AppName: "Field Notes",
			Summary: "Documentation bundle ready",
			Body: []string{
				"All checks passed and the preview is ready to review.",
				"Open the local site to inspect the new pages.",
			},
			Urgency: notify.UrgencyNormal,
			Created: now,
		},
		{
			ID:      1,
			AppName: "Aster",
			Summary: "Added to queue",
			Body: []string{
				"Night Drive by Violet Arc will play after the current track.",
			},
			Urgency: notify.UrgencyNormal,
			Created: now,
		},
	}
	return notify.RenderWebsiteStrip(websiteCaptureScale, faces, theme.BarTop, toasts, 0, now)
}

type websiteCaptureWriter struct {
	scene    *websitecapture.Scene
	assets   string
	manifest websitecapture.Manifest
}

func newWebsiteCaptureWriter(t *testing.T, outDir string) *websiteCaptureWriter {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(outDir, "screenshots"), 0o755); err != nil {
		t.Fatalf("create screenshots dir: %v", err)
	}
	return &websiteCaptureWriter{
		scene:  websitecapture.NewScene(websiteCaptureScale),
		assets: outDir,
		manifest: websitecapture.Manifest{
			WallpaperVersion: websitecapture.WallpaperVersion,
			SourceRevision:   websitecapture.SourceRevision,
			CaptureScale:     int(websiteCaptureScale),
		},
	}
}

func (w *websiteCaptureWriter) save(t *testing.T, name, fixture string, img *image.NRGBA, logicalW, logicalH, originX int32, anchors []websitecapture.Anchor) {
	t.Helper()
	bounds := img.Bounds()
	wantW, wantH := int(logicalW*websiteCaptureScale), int(logicalH*websiteCaptureScale)
	if bounds.Dx() != wantW || bounds.Dy() != wantH {
		t.Fatalf("%s: physical size %dx%d, want %dx%d", name, bounds.Dx(), bounds.Dy(), wantW, wantH)
	}
	path := filepath.Join(w.assets, "screenshots", name)
	if err := websitecapture.WritePNG(path, img); err != nil {
		t.Fatalf("%s: write PNG: %v", name, err)
	}
	sum, err := websitecapture.FileSHA256(path)
	if err != nil {
		t.Fatalf("%s: hash: %v", name, err)
	}
	if anchors == nil {
		anchors = []websitecapture.Anchor{}
	}
	w.manifest.Images = append(w.manifest.Images, websitecapture.ManifestImage{
		File:             name,
		LogicalWidth:     int(logicalW),
		LogicalHeight:    int(logicalH),
		PhysicalWidth:    wantW,
		PhysicalHeight:   wantH,
		CaptureScale:     int(websiteCaptureScale),
		Fixture:          fixture,
		CropOrigin:       [2]int{int(originX), 0},
		Annotations:      anchors,
		SourceRevision:   websitecapture.SourceRevision,
		WallpaperVersion: websitecapture.WallpaperVersion,
		SHA256:           sum,
	})
}

func anchorAt(id, label string, x, y, width, height float64) websitecapture.Anchor {
	return websitecapture.Anchor{
		ID:    id,
		Label: label,
		X:     round4(x / width),
		Y:     round4(y / height),
	}
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func composeMenuScene(scene *websitecapture.Scene, faces *render.FaceSet, now time.Time, width, originX int32, card *menu.WebsiteCard, anchor menu.Anchor) (*image.NRGBA, int32, int32, int32) {
	height := int32(theme.BarHeight) + card.Height + 16
	base := scene.Crop(originX, width, height)
	barCapture := bar.RenderWebsiteBar(width, websiteCaptureScale, faces, now)
	barCapture.Surface.Composite(base, 0, 0)
	cardX := card.Left(anchor, width)
	card.Surface.Composite(base, cardX, theme.BarHeight)
	return base, width, height, cardX
}

func TestWebsiteCaptures(t *testing.T) {
	outDir := os.Getenv("WEBSITE_CAPTURE_OUT")
	if outDir == "" {
		t.Skip("WEBSITE_CAPTURE_OUT is unset; run scripts/render-website.sh")
	}
	prevOpacity := theme.SurfaceOpacity.Load()
	prevRadius, hadRadius := theme.BorderRadiusOverride()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	theme.SetBorderRadius(14)
	t.Cleanup(func() {
		theme.SurfaceOpacity.Store(prevOpacity)
		if hadRadius {
			theme.SetBorderRadius(prevRadius)
		} else {
			theme.SetBorderRadius(-1)
		}
	})

	faces, err := websitecapture.LoadFaces(websiteCaptureScale)
	if err != nil {
		t.Fatalf("load capture faces: %v", err)
	}
	now := websitecapture.SessionTime()
	writer := newWebsiteCaptureWriter(t, outDir)

	// Overlays are explicitly pinned to the top edge for the capture session:
	// notify_position = "top" and osd_position = "top". The production
	// placement helpers below resolve the real top insets under the bar.
	captureBarPlacement := theme.BarPlacement{Position: theme.BarTop, Height: theme.BarHeight}
	captureNotifyPlacement := theme.OverlayPlacement{Bar: captureBarPlacement, Position: theme.OverlayTop}
	captureOSDPlacement := theme.OverlayPlacement{Bar: captureBarPlacement, Position: theme.OverlayTop}
	notifyTopInset := theme.NotifyEdgeInset
	if captureNotifyPlacement.SameEdgeAsBar() {
		notifyTopInset += captureNotifyPlacement.Bar.Offset()
	}

	// Shared native bar scene at 712 logical px. Battery, Wi-Fi and Volume use
	// their production right-section anchor, flushing the card to the output's
	// right edge; Media and the layout editor stay centred.
	batteryAnchor := cardAnchor(settings.SectionRight)
	mediaAnchor := cardAnchor(settings.SectionCenter)
	// Calm backdrop origin for menus and overlays: the procedural sun sits near
	// x=461 in the master, so this crop keeps its disc off dark translucent
	// surfaces. The wide hero keeps the balanced left-edge framing.
	const calmOrigin int32 = 560

	batteryCard := websiteBatteryCard(faces)
	heroHeight := int32(theme.BarHeight) + batteryCard.Height + 16

	heroBase := writer.scene.Crop(0, 712, heroHeight)
	heroBar := bar.RenderWebsiteBar(712, websiteCaptureScale, faces, now)
	heroBar.Surface.Composite(heroBase, 0, 0)
	heroCardX := batteryCard.Left(batteryAnchor, 712)
	batteryCard.Surface.Composite(heroBase, heroCardX, theme.BarHeight)
	writer.save(t, "hero-battery.png", "hero-battery", heroBase, 712, heroHeight, 0, nil)

	// Mobile hero: the same right-anchored battery card in a 288 px crop with
	// an 8 px left allowance and zero artificial right inset.
	mobileOrigin := calmOrigin
	mobileBase := writer.scene.Crop(mobileOrigin, 288, heroHeight)
	mobileBar := bar.RenderWebsiteBarWithOptions(288, websiteCaptureScale, faces, now, bar.WebsiteBarOptions{OmitCenter: true})
	mobileBar.Surface.Composite(mobileBase, 0, 0)
	heroMobileCardX := batteryCard.Left(batteryAnchor, 288)
	batteryCard.Surface.Composite(mobileBase, heroMobileCardX, theme.BarHeight)
	writer.save(t, "hero-battery-mobile.png", "hero-battery-mobile", mobileBase, 288, heroHeight, mobileOrigin, nil)

	// Full bar anatomy strip, 712 x 64 (28 px bar plus wallpaper beneath).
	barHeight := int32(64)
	barBase := writer.scene.Crop(0, 712, barHeight)
	heroBar.Surface.Composite(barBase, 0, 0)
	barAnchors := []websitecapture.Anchor{
		anchorAt("workspaces", "Workspaces", float64((heroBar.WorkspacesSpan[0]+heroBar.WorkspacesSpan[1])/2), 14, 712, 64),
		anchorAt("media", "Media", float64((heroBar.MediaSpan[0]+heroBar.MediaSpan[1])/2), 14, 712, 64),
		anchorAt("system", "System", float64((heroBar.RightSpan[0]+heroBar.RightSpan[1])/2), 14, 712, 64),
	}
	writer.save(t, "bar.png", "bar-anatomy", barBase, 712, barHeight, 0, barAnchors)

	// Native detail crops for narrow screens, all derived from bar.png.
	leftCropW := int32(288)
	leftCrop := cropLogical(barBase, 0, leftCropW, barHeight, websiteCaptureScale)
	writer.save(t, "bar-left.png", "bar-detail-left", leftCrop, leftCropW, barHeight, 0, nil)
	centerW := int32(288)
	mediaCenter := (heroBar.MediaSpan[0] + heroBar.MediaSpan[1]) / 2
	centerX := clampInt32(mediaCenter-centerW/2, 0, 712-centerW)
	centerCrop := cropLogical(barBase, centerX, centerW, barHeight, websiteCaptureScale)
	writer.save(t, "bar-center.png", "bar-detail-center", centerCrop, centerW, barHeight, centerX, nil)
	rightW := int32(288)
	rightX := int32(712) - rightW
	rightCrop := cropLogical(barBase, rightX, rightW, barHeight, websiteCaptureScale)
	writer.save(t, "bar-right.png", "bar-detail-right", rightCrop, rightW, barHeight, rightX, nil)

	// Annotated battery reference.
	batteryBase, batteryW, batteryH, batteryCardX := composeMenuScene(writer.scene, faces, now, 312, calmOrigin, batteryCard, batteryAnchor)
	batteryAnchors := []websitecapture.Anchor{}
	var segmentRowIndex int
	for _, row := range batteryCard.Rows {
		yCenter := float64(theme.BarHeight + row.Top + row.Height/2)
		switch {
		case row.Item.Meter && row.Item.Static:
			batteryAnchors = append(batteryAnchors, anchorAt("charge", "Charge", float64(batteryCardX)+float64(batteryCard.Width)*0.75, yCenter, float64(batteryW), float64(batteryH)))
		case len(row.Item.Segments) > 0 && segmentRowIndex == 0:
			segmentRowIndex++
			batteryAnchors = append(batteryAnchors, anchorAt("power-mode", "Power mode", float64(batteryCardX)+float64(batteryCard.Width)*0.50, yCenter, float64(batteryW), float64(batteryH)))
		case len(row.Item.Segments) > 0:
			segmentRowIndex++
			batteryAnchors = append(batteryAnchors, anchorAt("charge-limit", "Charge limit", float64(batteryCardX)+float64(batteryCard.Width)*0.50, yCenter, float64(batteryW), float64(batteryH)))
		}
	}
	if len(batteryAnchors) != 3 {
		t.Fatalf("battery anchors = %d, want 3", len(batteryAnchors))
	}
	writer.save(t, "menu-battery.png", "menu-battery", batteryBase, batteryW, batteryH, calmOrigin, batteryAnchors)

	// Layout editor.
	layoutCard := websiteLayoutCard(faces)
	layoutBase, layoutW, layoutH, layoutCardX := composeMenuScene(writer.scene, faces, now, 492, calmOrigin, layoutCard, menu.AnchorCenter)
	layoutAnchors := make([]websitecapture.Anchor, 0, 3)
	for i, label := range []string{"Left", "Center", "Right"} {
		layoutAnchors = append(layoutAnchors, anchorAt(strings.ToLower(label), label,
			float64(layoutCardX+layoutCard.ColumnCenters[i]),
			float64(theme.BarHeight+layoutCard.LayoutHeaderY),
			float64(layoutW), float64(layoutH)))
	}
	writer.save(t, "menu-layout.png", "menu-layout", layoutBase, layoutW, layoutH, calmOrigin, layoutAnchors)

	// Network controls.
	wifiCard := websiteWifiCard(faces)
	wifiBase, wifiW, wifiH, _ := composeMenuScene(writer.scene, faces, now, 492, calmOrigin, wifiCard, batteryAnchor)
	writer.save(t, "menu-wifi.png", "menu-wifi", wifiBase, wifiW, wifiH, calmOrigin, nil)

	// Audio controls.
	volumeCardFixture := websiteVolumeCard(faces)
	volumeBase, volumeW, volumeH, volumeCardX := composeMenuScene(writer.scene, faces, now, 472, calmOrigin, volumeCardFixture, batteryAnchor)
	volumeAnchors := []websitecapture.Anchor{}
	for _, row := range volumeCardFixture.Rows {
		yCenter := float64(theme.BarHeight + row.Top + row.Height/2)
		switch {
		case row.Item.Split:
			volumeAnchors = append(volumeAnchors,
				anchorAt("output", "Output", float64(volumeCardX)+float64(volumeCardFixture.Width)*0.27, yCenter, float64(volumeW), float64(volumeH)),
				anchorAt("input", "Input", float64(volumeCardX)+float64(volumeCardFixture.Width)*0.73, yCenter, float64(volumeW), float64(volumeH)),
			)
		case row.Item.Section && row.Label == "apps":
			volumeAnchors = append(volumeAnchors, anchorAt("applications", "Applications", float64(volumeCardX)+float64(volumeCardFixture.Width)*0.50, yCenter, float64(volumeW), float64(volumeH)))
		}
	}
	if len(volumeAnchors) != 3 {
		t.Fatalf("volume anchors = %d, want 3", len(volumeAnchors))
	}
	writer.save(t, "menu-volume.png", "menu-volume", volumeBase, volumeW, volumeH, calmOrigin, volumeAnchors)

	// Media and player controls.
	mediaCardFixture := websiteMediaCard(faces)
	mediaBase, mediaW, mediaH, _ := composeMenuScene(writer.scene, faces, now, 492, calmOrigin, mediaCardFixture, mediaAnchor)
	writer.save(t, "menu-media.png", "menu-media", mediaBase, mediaW, mediaH, calmOrigin, nil)

	// Two settled synthetic notifications, top pinned under the bar. The narrow
	// capture omits the centre media label so it never ellipsizes.
	notificationOrigin := calmOrigin
	strip := websiteNotifications(faces, now)
	if strip.Width != 372-16 {
		t.Fatalf("notification strip width = %d, want 340+16=356", strip.Width)
	}
	notifyHeight := notifyTopInset + strip.Height + 16
	notifyBase := writer.scene.Crop(notificationOrigin, 372, notifyHeight)
	notifyBar := bar.RenderWebsiteBarWithOptions(372, websiteCaptureScale, faces, now, bar.WebsiteBarOptions{OmitCenter: true})
	notifyBar.Surface.Composite(notifyBase, 0, 0)
	strip.Surface.Composite(notifyBase, 16, notifyTopInset)
	writer.save(t, "notification-strip.png", "notification-strip", notifyBase, 372, notifyHeight, notificationOrigin, nil)

	// Five native OSD states: the first at its real pinned top position under
	// the bar, the remaining four aligned editorial comparison states.
	levels := []osd.Level{
		{Percent: 60, Source: osd.SourceVolume},
		{Percent: 60, Source: osd.SourceBrightness},
		{Percent: 60, Muted: true, Source: osd.SourceVolume},
		{Percent: 0, Source: osd.SourceVolume},
		{Percent: 200, Source: osd.SourceVolume},
	}
	osdLabels := []struct{ id, label string }{
		{"volume-60", "Volume 60%"},
		{"brightness-60", "Brightness 60%"},
		{"muted-volume-60", "Muted volume 60%"},
		{"volume-0", "Volume 0%"},
		{"amplified-volume-200", "Amplified volume 200%"},
	}
	osdOrigin := calmOrigin
	osdRowPitch := int32(theme.OSDHeight) + 5
	osdFirstY := int32(theme.BarHeight) + theme.OSDBarGap
	osdHeight := osdFirstY + 5*int32(theme.OSDHeight) + 4*5 + 16
	osdX, resolvedOSDY := osd.Origin(288, osdHeight, captureOSDPlacement)
	if osdX != (288-theme.OSDWidth)/2 || resolvedOSDY != osdFirstY {
		t.Fatalf("pinned OSD origin = (%d,%d), want (%d,%d)", osdX, resolvedOSDY, (288-theme.OSDWidth)/2, osdFirstY)
	}
	osdBase := writer.scene.Crop(osdOrigin, 288, osdHeight)
	osdBar := bar.RenderWebsiteBarWithOptions(288, websiteCaptureScale, faces, now, bar.WebsiteBarOptions{OmitCenter: true})
	osdBar.Surface.Composite(osdBase, 0, 0)
	osdAnchors := make([]websitecapture.Anchor, 0, 5)
	for i, level := range levels {
		capsule := osd.RenderWebsiteCapsule(websiteCaptureScale, faces, level)
		y := osdFirstY + int32(i)*osdRowPitch
		capsule.Surface.Composite(osdBase, osdX, y)
		osdAnchors = append(osdAnchors, anchorAt(osdLabels[i].id, osdLabels[i].label,
			288-24, float64(y)+float64(theme.OSDHeight)/2, 288, float64(osdHeight)))
	}
	writer.save(t, "osd-states.png", "osd-states", osdBase, 288, osdHeight, osdOrigin, osdAnchors)

	// Compact playing media pill on the same wallpaper without a bar rail.
	compactFrame := island.Frame{
		Mode:       island.ModeMedia,
		Now:        now,
		Media:      island.MediaInfo{Title: bar.WebsiteMediaTitle, Artist: bar.WebsiteMediaArtist, Playing: true, Visible: true},
		PillW:      220,
		PillH:      28,
		PillRadius: 14,
	}
	compactPill := island.RenderWebsitePill(websiteCaptureScale, faces, compactFrame)
	compactOrigin := int32(360)
	compactHeight := int32(6) + 28 + 16
	compactBase := writer.scene.Crop(compactOrigin, 288, compactHeight)
	compactOffsetX := int32(34) - compactPill.Pill.X
	if compactOffsetX+compactPill.Pill.X != 34 {
		t.Fatalf("compact pill offset = %d, want left 34", compactOffsetX+compactPill.Pill.X)
	}
	compactPill.Surface.Composite(compactBase, compactOffsetX, 0)
	writer.save(t, "pill-media.png", "pill-media", compactBase, 288, compactHeight, compactOrigin, nil)

	// Expanded media controls in the native expanded tier.
	expandedFrame := island.Frame{
		Mode:       island.ModeExpanded,
		Panel:      island.PanelMedia,
		Now:        now,
		Media:      island.MediaInfo{Title: bar.WebsiteMediaTitle, Artist: bar.WebsiteMediaArtist, Playing: true, Visible: true},
		PillW:      float64(theme.IslandMediaWidth),
		PillH:      float64(theme.IslandMediaHeight),
		PillRadius: float64(theme.IslandPanelRadius),
	}
	expandedPill := island.RenderWebsitePill(websiteCaptureScale, faces, expandedFrame)
	expandedOrigin := int32(300)
	expandedHeight := int32(6) + int32(theme.IslandMediaHeight) + 16
	expandedBase := writer.scene.Crop(expandedOrigin, 376, expandedHeight)
	expandedOffsetX := int32(16) - expandedPill.Pill.X
	expandedPill.Surface.Composite(expandedBase, expandedOffsetX, 0)
	writer.save(t, "pill-expanded.png", "pill-expanded", expandedBase, 376, expandedHeight, expandedOrigin, nil)

	if err := websitecapture.WriteManifest(filepath.Join(outDir, "screenshots", "manifest.json"), writer.manifest); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	// Regenerate the 1200x630 social preview from the same hero composition.
	if err := writeWebsiteOG(filepath.Join(outDir, "obar-og.png"), heroBase); err != nil {
		t.Fatalf("write og image: %v", err)
	}
	t.Logf("rendered %d screenshots into %s", len(writer.manifest.Images), outDir)
}

func cropLogical(img *image.NRGBA, x, width, height, scale int32) *image.NRGBA {
	px := int(x * scale)
	pw := int(width * scale)
	ph := int(height * scale)
	dst := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	for row := 0; row < ph; row++ {
		srcStart := row*img.Stride + px*4
		dstStart := row * dst.Stride
		copy(dst.Pix[dstStart:dstStart+pw*4], img.Pix[srcStart:srcStart+pw*4])
	}
	return dst
}

func clampInt32(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func downsample2x(img *image.NRGBA) *image.NRGBA {
	w := img.Bounds().Dx() / 2
	h := img.Bounds().Dy() / 2
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, b, a uint32
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					off := (y*2+dy)*img.Stride + (x*2+dx)*4
					r += uint32(img.Pix[off])
					g += uint32(img.Pix[off+1])
					b += uint32(img.Pix[off+2])
					a += uint32(img.Pix[off+3])
				}
			}
			off := y*dst.Stride + x*4
			dst.Pix[off+0] = uint8(r / 4)
			dst.Pix[off+1] = uint8(g / 4)
			dst.Pix[off+2] = uint8(b / 4)
			dst.Pix[off+3] = uint8(a / 4)
		}
	}
	return dst
}

func writeWebsiteOG(path string, hero2x *image.NRGBA) error {
	const width, height = 1200, 630
	paper := color.RGBA{0xF6, 0xF4, 0xEE, 0xff}
	ink := color.RGBA{0x20, 0x20, 0x1E, 0xff}
	secondary := color.RGBA{0x60, 0x5F, 0x59, 0xff}
	surface := websitecapture.NewSurface(width, height, 1)
	canvas := &render.Canvas{Pix: surface.Pix, W: width, H: height, Stride: width * 4}
	canvas.Fill(paper)
	brandFace, err := render.LoadFace(theme.ModuleFontPattern, 22)
	if err != nil {
		return err
	}
	titleFace, err := render.LoadFace(theme.ModuleFontPattern, 52)
	if err != nil {
		return err
	}
	subFace, err := render.LoadFace(theme.WorkspaceFontPattern, 20)
	if err != nil {
		return err
	}
	canvas.DrawStringBold(&render.FaceSet{Primary: brandFace, Bold: brandFace}, 64, 82, "Obar", secondary)
	canvas.DrawStringBold(&render.FaceSet{Primary: titleFace, Bold: titleFace}, 64, 160, "A quieter Wayland bar.", ink)
	canvas.DrawString(&render.FaceSet{Primary: subFace}, 64, 208,
		"Switch workspaces, control your music and adjust your desktop without leaving the bar.", secondary)

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := 0; i+3 < len(surface.Pix); i += 4 {
		img.Pix[i+0] = surface.Pix[i+2]
		img.Pix[i+1] = surface.Pix[i+1]
		img.Pix[i+2] = surface.Pix[i+0]
		img.Pix[i+3] = 0xff
	}
	hero := downsample2x(hero2x)
	heroX := (width - hero.Bounds().Dx()) / 2
	heroY := 310
	for y := 0; y < hero.Bounds().Dy(); y++ {
		for x := 0; x < hero.Bounds().Dx(); x++ {
			src := y*hero.Stride + x*4
			dst := (heroY+y)*img.Stride + (heroX+x)*4
			copy(img.Pix[dst:dst+4], hero.Pix[src:src+4])
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return websitecapture.WritePNG(path, img)
}
