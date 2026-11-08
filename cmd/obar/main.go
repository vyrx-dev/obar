package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/clock"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/powerprofile"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

const version = "0.1.0-phase3"

func main() {
	startedAt := time.Now()

	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("obar", version)
		return
	}

	client, err := wl.Connect()
	if err != nil {
		log.Fatalf("obar: %v", err)
	}
	defer client.Close()

	niriClient := niri.NewClient()
	clockClient := clock.New()
	defer clockClient.Close()
	resumeUpdates := clock.WatchResume()
	batteryClient := battery.New()

	pointer, err := wl.NewPointer(client)
	if err != nil {
		log.Printf("obar: pointer input: %v", err)
	}
	keyboard, err := wl.NewKeyboard(client)
	if err != nil {
		log.Printf("obar: keyboard input: %v", err)
	}
	defer pointer.Close()
	defer keyboard.Close()

	bars := make(map[*wl.Output]*bar.Bar)
	batteryMenus := make(map[*bar.Bar]*menu.Menu)

	type barClick struct {
		bar     *bar.Bar
		battery bool
	}
	type profilesResult struct {
		request  uint64
		profiles []string
		current  string
		err      error
	}
	// The pointer handler runs on the dispatch goroutine; it only posts a
	// click here so a powerprofilesctl call can never block input. All menu
	// bookkeeping stays on the main goroutine.
	barClicks := make(chan barClick, 8)
	profilesResults := make(chan profilesResult, 4)
	profileSet := make(chan string, 4)

	var batteryMenu *menu.Menu
	var batteryMenuBar *bar.Bar
	var batteryPending *bar.Bar
	var batteryRequest uint64
	var profilesCache []string
	var currentProfile string
	var refreshInFlight bool

	closeBatteryMenu := func() {
		m := batteryMenu
		batteryMenu, batteryMenuBar = nil, nil
		if m != nil {
			m.Close()
		}
	}
	destroyBarMenu := func(b *bar.Bar) {
		m := batteryMenus[b]
		delete(batteryMenus, b)
		if batteryMenu == m {
			batteryMenu, batteryMenuBar = nil, nil
		}
		if batteryPending == b {
			batteryPending = nil
			batteryRequest++
		}
		if m != nil {
			m.Destroy()
		}
	}
	openBatteryMenu := func(b *bar.Bar) {
		if bars[b.Output()] != b {
			return
		}
		m := batteryMenus[b]
		if m == nil {
			m = menu.New(client, b.Output(), b.Scale(), b.Faces(), pointer, keyboard, func(name string) {
				go func() {
					if err := powerprofile.Set(name); err != nil {
						log.Printf("obar: %v", err)
						return
					}
					profileSet <- name
				}()
			})
			batteryMenus[b] = m
		}
		if err := m.Open(b.BatteryPopupAnchor(), profilesCache, currentProfile); err != nil {
			log.Printf("obar: power menu: %v", err)
			m.Close()
			return
		}
		batteryMenu, batteryMenuBar = m, b
	}
	refreshProfiles := func() {
		if refreshInFlight {
			return
		}
		refreshInFlight = true
		go func() {
			profiles, current, err := powerprofile.List()
			profilesResults <- profilesResult{profiles: profiles, current: current, err: err}
		}()
	}
	clickBattery := func(b *bar.Bar) {
		if batteryMenu != nil && batteryMenuBar == b && batteryMenu.IsOpen() {
			// Same battery clicked again: toggle the open menu shut.
			closeBatteryMenu()
			return
		}
		if batteryMenu != nil && batteryMenuBar != b {
			closeBatteryMenu()
		}
		if batteryPending == b {
			// A second click while the first read is in flight cancels it.
			batteryPending = nil
			batteryRequest++
			return
		}
		if len(profilesCache) > 0 {
			// Open at once from the cache and refresh it in the background.
			openBatteryMenu(b)
			refreshProfiles()
			return
		}
		batteryPending = b
		batteryRequest++
		request := batteryRequest
		go func() {
			profiles, current, err := powerprofile.List()
			profilesResults <- profilesResult{request: request, profiles: profiles, current: current, err: err}
		}()
	}
	invalidateAll := func() {
		for _, b := range bars {
			b.Invalidate()
		}
	}
	facesByScale := make(map[int32]*render.FaceSet)

	var firstFrameOnce sync.Once
	var unnamedOutputOnce sync.Once
	onFirstFrame := func() {
		firstFrameOnce.Do(func() {
			fmt.Printf("first-frame-us=%d\n", time.Since(startedAt).Microseconds())
		})
	}

	facesFor := func(scale int32) (*render.FaceSet, error) {
		if faces, ok := facesByScale[scale]; ok {
			return faces, nil
		}
		primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize*scale))
		if err != nil {
			return nil, fmt.Errorf("load workspace font: %w", err)
		}
		bold, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize*scale))
		if err != nil {
			log.Printf("obar: clock font: %v (using regular weight)", err)
			bold = nil
		}
		faces := &render.FaceSet{Primary: primary, Bold: bold}
		facesByScale[scale] = faces
		return faces, nil
	}

	addBar := func(output *wl.Output) error {
		if _, exists := bars[output]; exists {
			return nil
		}
		info := output.Snapshot()
		scale := info.Scale
		if scale < 1 {
			scale = 1
		}
		faces, err := facesFor(scale)
		if err != nil {
			return err
		}
		if info.DisplayName == "" {
			unnamedOutputOnce.Do(func() {
				log.Printf("obar: output %d has no connector name; showing all workspaces", output.Name)
			})
		}
		b, err := bar.New(client, output, info, faces, niriClient, batteryClient, onFirstFrame)
		if err != nil {
			return fmt.Errorf("bar for output %q: %w", info.DisplayName, err)
		}
		if pointer != nil {
			pointer.On(b.LayerSurface().Surface(), func(x, y int32, button uint32) {
				if button != wl.BtnLeft {
					return
				}
				select {
				case barClicks <- barClick{bar: b, battery: b.BatteryContains(x, y)}:
				default:
				}
			})
		}
		bars[output] = b
		return nil
	}
	removeBar := func(output *wl.Output) {
		b, ok := bars[output]
		if !ok {
			return
		}
		destroyBarMenu(b)
		if pointer != nil {
			pointer.Forget(b.LayerSurface().Surface())
		}
		b.Destroy()
		delete(bars, output)
	}

	for _, output := range client.OutputsSnapshot() {
		if err := addBar(output); err != nil {
			log.Fatalf("obar: %v", err)
		}
	}
	if len(bars) == 0 {
		log.Fatal("obar: no outputs found")
	}

	dispatchErrors := make(chan error, 1)
	go func() {
		for {
			if err := client.Dispatch(); err != nil {
				dispatchErrors <- err
				return
			}
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	refreshProfiles()

	for {
		select {
		case <-niriClient.Updates():
			invalidateAll()
		case <-clockClient.Updates():
			invalidateAll()
		case <-resumeUpdates:
			invalidateAll()
		case <-batteryClient.Updates():
			invalidateAll()
		case click := <-barClicks:
			if bars[click.bar.Output()] != click.bar {
				continue
			}
			if click.battery {
				clickBattery(click.bar)
			} else {
				closeBatteryMenu()
			}
		case result := <-profilesResults:
			if result.request != 0 {
				if result.request != batteryRequest || batteryPending == nil {
					continue
				}
				b := batteryPending
				batteryPending = nil
				if result.err != nil {
					log.Printf("obar: power profiles: %v", result.err)
					continue
				}
				profilesCache, currentProfile = result.profiles, result.current
				openBatteryMenu(b)
				refreshProfiles()
				continue
			}
			refreshInFlight = false
			if result.err == nil {
				profilesCache, currentProfile = result.profiles, result.current
			}
		case name := <-profileSet:
			currentProfile = name
		case event := <-client.OutputEvents():
			switch event.Kind {
			case wl.OutputReady:
				if err := addBar(event.Output); err != nil {
					log.Printf("obar: hot-plug %q: %v", event.Output.Snapshot().DisplayName, err)
				}
			case wl.OutputChanged:
				removeBar(event.Output)
				if err := addBar(event.Output); err != nil {
					log.Printf("obar: reconfigure %q: %v", event.Output.Snapshot().DisplayName, err)
				}
			case wl.OutputRemoved:
				removeBar(event.Output)
			}
		case err := <-dispatchErrors:
			log.Fatalf("obar: %v", err)
		case <-signals:
			closeBatteryMenu()
			for output := range bars {
				removeBar(output)
			}
			return
		}
	}
}
