//go:build websitecapture

package main

import (
	"image"
	stddraw "image/draw"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"

	"github.com/vyrx-dev/obar/internal/aiusage"
	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/bluetooth"
	"github.com/vyrx-dev/obar/internal/github"
	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/nixupdate"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/osd"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/timer"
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

func websiteUpdatesCard(faces *render.FaceSet, now time.Time) *menu.WebsiteCard {
	lastUpdate := now.Add(-3 * 24 * time.Hour)
	nixDetail := nixupdate.Detail{
		Status:          nixupdate.Status{Days: 3},
		Release:         "26.11",
		RunningRev:      "a1b2c3d",
		LockedRev:       "a1b2c3d",
		Generation:      4,
		GenerationCount: 4,
		LastRebuild:     lastUpdate,
		LastUpdate:      lastUpdate,
		Generations: []nixupdate.Generation{
			{Number: 4, Date: now.Add(-3 * 24 * time.Hour), Current: true},
			{Number: 3, Date: now.Add(-10 * 24 * time.Hour)},
			{Number: 2, Date: now.Add(-24 * 24 * time.Hour)},
			{Number: 1, Date: now.Add(-45 * 24 * time.Hour)},
		},
	}
	detail := lastupdate.Detail{
		Status: lastupdate.Status{
			Days:       3,
			LastUpdate: lastUpdate,
			Distro:     lastupdate.Distro{ID: "nixos", Family: lastupdate.FamilyNixOS, DisplayName: "NixOS"},
		},
		Nix: &nixDetail,
	}
	header, items := updateMenuItems(detail, now, faces)
	return menu.RenderWebsiteCard(theme.NixMenuWidth, theme.NixMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionLeft), header, items, func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
		})
}

func websiteCPUCard(faces *render.FaceSet) *menu.WebsiteCard {
	procs := []system.ProcCPU{
		{Name: "aster", Percent: 4},
		{Name: "field-notes", Percent: 3},
		{Name: "lumen-render", Percent: 2},
		{Name: "maple-sync", Percent: 2},
		{Name: "orbital", Percent: 1},
	}
	items := cpuMenuItems(
		system.Snapshot{CPUPercent: 14, CPUOK: true},
		[]int{9, 22, 7, 34, 12, 18, 6, 15},
		[3]float64{0.42, 0.38, 0.31}, true,
		54, true,
		procs, false,
	)
	return menu.RenderWebsiteCard(theme.CPUMenuWidth, theme.CPUMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), menu.Header{}, items, func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
		})
}

func websiteMemoryCard(faces *render.FaceSet) *menu.WebsiteCard {
	const gib = uint64(1 << 30)
	detail := system.MemoryDetail{
		TotalBytes:     32 * gib,
		UsedBytes:      8160437862,
		Percent:        24,
		SwapTotalBytes: 8 * gib,
		SwapUsedBytes:  1288490189,
		SwapPercent:    15,
		Top: []system.ProcMem{
			{Name: "aster", Bytes: 1932735283},
			{Name: "field-notes", Bytes: 1288490189},
			{Name: "lumen-render", Bytes: 985661440},
			{Name: "maple-sync", Bytes: 536870912},
			{Name: "orbital", Bytes: 335544320},
		},
	}
	header, items := memoryMenuItems(detail, true)
	return menu.RenderWebsiteCard(theme.MemoryMenuWidth, theme.MemoryMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), header, items, func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
		})
}

func websiteDiskCard(faces *render.FaceSet) *menu.WebsiteCard {
	const gib = uint64(1 << 30)
	root := system.DiskMount{
		Source:     "fixture-root",
		Mount:      "/",
		FSType:     "ext4",
		TotalBytes: 460 * gib,
		UsedBytes:  142 * gib,
		AvailBytes: 318 * gib,
		Percent:    31,
	}
	folders := []system.DiskFolder{
		{Name: "Downloads", Path: "/home/fixture/Downloads", ResolvedPath: "/home/fixture/Downloads", Bytes: 42 * gib, Source: "fixture-root"},
		{Name: "Pictures", Path: "/home/fixture/Pictures", ResolvedPath: "/home/fixture/Pictures", Bytes: 38 * gib, Source: "fixture-root"},
		{Name: "Projects", Path: "/home/fixture/Projects", ResolvedPath: "/home/fixture/Projects", Bytes: 31 * gib, Source: "fixture-root"},
		{Name: "Videos", Path: "/home/fixture/Videos", ResolvedPath: "/home/fixture/Videos", Bytes: 22 * gib, Source: "fixture-root"},
	}
	header, items := diskMenuItems([]system.DiskMount{root}, nil, folders, false)
	return menu.RenderWebsiteCard(theme.DiskMenuWidth, theme.DiskMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), header, items, func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
		})
}

func websiteAICard(faces *render.FaceSet, now time.Time) *menu.WebsiteCard {
	fetchedAt := now.Add(-2 * time.Minute)
	rollingReset := now.Add(2*time.Hour + 13*time.Minute)
	weeklyReset := now.Add(4*24*time.Hour + 6*time.Hour)
	rollingWindow := int64(5 * time.Hour / time.Second)
	weeklyWindow := int64(7 * 24 * time.Hour / time.Second)
	report := aiusage.Report{
		SchemaVersion: 1,
		Entries: []aiusage.Entry{{
			ID:          "alder@fixture",
			DisplayName: "Alder",
			Name:        "Alder",
			Brand:       "alder",
			Plan:        "Studio",
			Status:      "ready",
			FetchedAt:   &fetchedAt,
			Metrics: []aiusage.Metric{
				{Label: "rolling", Percent: 18, ResetAt: &rollingReset, WindowSecs: &rollingWindow},
				{Label: "weekly", Percent: 42, ResetAt: &weeklyReset, WindowSecs: &weeklyWindow},
			},
		}},
	}
	header, items := aiMenuItems(aiCardView{report: report, now: now})
	return menu.RenderWebsiteCard(theme.AIMenuWidth, theme.AIMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), header, items, func(m *menu.Menu) {
			m.SetBarInset(0)
			m.SetTextIndent(26)
			m.SetBoxInset(12)
			m.SetBoxFill(theme.MenuBoxFill)
		})
}

func websiteGitHubCard(faces *render.FaceSet, now time.Time) *menu.WebsiteCard {
	threads := []github.Thread{
		{
			ID:          "1001",
			Repo:        "acme/wayland-tools",
			Reason:      "review_requested",
			Title:       "Add calendar palette tokens",
			SubjectType: "PullRequest",
			UpdatedAt:   now.Add(-12 * time.Minute),
			URL:         "https://github.com/acme/wayland-tools/pull/42",
			Unread:      true,
		},
		{
			ID:          "1002",
			Repo:        "acme/wayland-tools",
			Reason:      "mention",
			Title:       "Document the capture pipeline",
			SubjectType: "Issue",
			UpdatedAt:   now.Add(-2 * time.Hour),
			URL:         "https://github.com/acme/wayland-tools/issues/17",
			Unread:      true,
		},
		{
			ID:          "1003",
			Repo:        "acme/wayland-tools",
			Reason:      "ci_activity",
			Title:       "Nightly icons build",
			SubjectType: "CheckSuite",
			UpdatedAt:   now.Add(-5 * time.Hour),
			URL:         "https://github.com/acme/wayland-tools/actions/runs/9",
			Unread:      true,
		},
	}
	view := githubCardView{
		threads:       threads,
		threadsOK:     true,
		now:           now,
		tab:           githubTabNotifications,
		enabled:       true,
		available:     true,
		authenticated: true,
	}
	header, items := githubMenuItems(view)
	return menu.RenderWebsiteCard(theme.GitHubMenuWidth, theme.GitHubMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), header, items, func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
		})
}

func websiteBluetoothCard(faces *render.FaceSet) *menu.WebsiteCard {
	snapshot := bluetooth.Snapshot{
		Present:     true,
		Powered:     true,
		Name:        "hci0",
		AdapterPath: "/org/bluez/hci0",
		Devices: []bluetooth.Device{
			{
				Path: "/org/bluez/hci0/dev_A1_A2_A3_A4_A5_A6", Address: "A1:A2:A3:A4:A5:A6",
				Name: "Aerie Earbuds", Named: true, Icon: "audio-earbuds",
				Paired: true, Bonded: true, Connected: true,
				Battery: 86, HasBattery: true,
			},
			{
				Path: "/org/bluez/hci0/dev_B1_B2_B3_B4_B5_B6", Address: "B1:B2:B3:B4:B5:B6",
				Name: "Maple Keyboard", Named: true, Icon: "input-keyboard",
				RSSI: -58, HasRSSI: true,
			},
			{
				Path: "/org/bluez/hci0/dev_C1_C2_C3_C4_C5_C6", Address: "C1:C2:C3:C4:C5:C6",
				Name: "Lumen Speaker", Named: true, Icon: "audio-speaker",
				RSSI: -64, HasRSSI: true,
			},
		},
	}
	header, items := bluetoothMenuItems(snapshot, nil, "", false, true)
	return menu.RenderWebsiteCard(theme.BluetoothMenuWidth, theme.BluetoothMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), header, items, func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
			m.SetBoxFill(theme.MenuBoxFill)
		})
}

func websiteCalendarCard(faces *render.FaceSet, now time.Time) *menu.WebsiteCard {
	return menu.RenderWebsiteCalendar(now, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
		})
}

func websiteTimerCard(faces *render.FaceSet) *menu.WebsiteCard {
	snapshot := timer.Snapshot{
		State:           timer.StateRunning,
		Mode:            timer.ModeStandard,
		Phase:           timer.PhaseFocus,
		Total:           25 * time.Minute,
		Remaining:       18*time.Minute + 42*time.Second,
		ProgressPercent: 25.2,
		ClockText:       "18:42",
	}
	items := timerMenuItems(snapshot, "")
	return menu.RenderWebsiteCard(theme.TimerMenuWidth, theme.TimerMenuMaxHeight, websiteCaptureScale,
		faces, cardAnchor(settings.SectionRight), menu.Header{}, items, func(m *menu.Menu) {
			m.SetBarInset(theme.MenuBarSideInset)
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

	// System, update, AI, GitHub, Bluetooth, calendar and timer cards.
	updatesCard := websiteUpdatesCard(faces, now)
	updatesBase, updatesW, updatesH, _ := composeMenuScene(writer.scene, faces, now, 312, calmOrigin, updatesCard, cardAnchor(settings.SectionLeft))
	writer.save(t, "menu-updates.png", "menu-updates", updatesBase, updatesW, updatesH, calmOrigin, nil)

	cpuCard := websiteCPUCard(faces)
	cpuBase, cpuW, cpuH, _ := composeMenuScene(writer.scene, faces, now, 312, calmOrigin, cpuCard, cardAnchor(settings.SectionRight))
	writer.save(t, "menu-cpu.png", "menu-cpu", cpuBase, cpuW, cpuH, calmOrigin, nil)

	memoryCard := websiteMemoryCard(faces)
	memoryBase, memoryW, memoryH, _ := composeMenuScene(writer.scene, faces, now, 312, calmOrigin, memoryCard, cardAnchor(settings.SectionRight))
	writer.save(t, "menu-memory.png", "menu-memory", memoryBase, memoryW, memoryH, calmOrigin, nil)

	diskCard := websiteDiskCard(faces)
	diskBase, diskW, diskH, _ := composeMenuScene(writer.scene, faces, now, 312, calmOrigin, diskCard, cardAnchor(settings.SectionRight))
	writer.save(t, "menu-disk.png", "menu-disk", diskBase, diskW, diskH, calmOrigin, nil)

	aiCard := websiteAICard(faces, now)
	aiBase, aiW, aiH, _ := composeMenuScene(writer.scene, faces, now, 492, calmOrigin, aiCard, cardAnchor(settings.SectionRight))
	writer.save(t, "menu-ai.png", "menu-ai", aiBase, aiW, aiH, calmOrigin, nil)

	githubCard := websiteGitHubCard(faces, now)
	githubBase, githubW, githubH, _ := composeMenuScene(writer.scene, faces, now, 492, calmOrigin, githubCard, cardAnchor(settings.SectionRight))
	writer.save(t, "menu-github.png", "menu-github", githubBase, githubW, githubH, calmOrigin, nil)

	bluetoothCard := websiteBluetoothCard(faces)
	bluetoothBase, bluetoothW, bluetoothH, _ := composeMenuScene(writer.scene, faces, now, 492, calmOrigin, bluetoothCard, cardAnchor(settings.SectionRight))
	writer.save(t, "menu-bluetooth.png", "menu-bluetooth", bluetoothBase, bluetoothW, bluetoothH, calmOrigin, nil)

	calendarCard := websiteCalendarCard(faces, now)
	calendarW := int32(372)
	calendarH := int32(theme.BarHeight) + calendarCard.Height + 16
	calendarBase := writer.scene.Crop(calmOrigin, calendarW, calendarH)
	calendarBar := bar.RenderWebsiteBarWithOptions(calendarW, websiteCaptureScale, faces, now, bar.WebsiteBarOptions{OmitCenter: true})
	calendarBar.Surface.Composite(calendarBase, 0, 0)
	calendarCard.Surface.Composite(calendarBase, calendarCard.Left(cardAnchor(settings.SectionRight), calendarW), theme.BarHeight)
	writer.save(t, "menu-calendar.png", "menu-calendar", calendarBase, calendarW, calendarH, calmOrigin, nil)

	timerCard := websiteTimerCard(faces)
	timerBase, timerW, timerH, _ := composeMenuScene(writer.scene, faces, now, 284, calmOrigin, timerCard, cardAnchor(settings.SectionRight))
	writer.save(t, "menu-timer.png", "menu-timer", timerBase, timerW, timerH, calmOrigin, nil)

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

	if err := websitecapture.WriteManifest(filepath.Join(outDir, "screenshots", "manifest.json"), writer.manifest); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	// Regenerate the 1200x630 social preview from the launch poster.
	if err := writeWebsiteSocialPoster(filepath.Join(outDir, "poster-og.jpg")); err != nil {
		t.Fatalf("write social preview: %v", err)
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

func writeWebsiteSocialPoster(path string) error {
	const width, height = 1200, 630
	poster, err := os.Open(filepath.Join("..", "..", "website", "assets", "poster.webp"))
	if err != nil {
		return err
	}
	defer poster.Close()
	src, err := webp.Decode(poster)
	if err != nil {
		return err
	}
	bounds := src.Bounds()
	scaledHeight := (bounds.Dy()*width + bounds.Dx()/2) / bounds.Dx()
	scaled := image.NewRGBA(image.Rect(0, 0, width, scaledHeight))
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), src, bounds, xdraw.Src, nil)
	top := (scaledHeight - height) / 2
	cropped := image.NewRGBA(image.Rect(0, 0, width, height))
	stddraw.Draw(cropped, cropped.Bounds(), scaled, image.Point{Y: top}, stddraw.Src)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(out, cropped, &jpeg.Options{Quality: 90}); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
