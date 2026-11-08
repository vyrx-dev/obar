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
	"github.com/vyrx-dev/obar/internal/clock"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

const version = "0.1.0-phase2"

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

	bars := make(map[*wl.Output]*bar.Bar)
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
		b, err := bar.New(client, output, info, faces, niriClient, onFirstFrame)
		if err != nil {
			return fmt.Errorf("bar for output %q: %w", info.DisplayName, err)
		}
		bars[output] = b
		return nil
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

	for {
		select {
		case <-niriClient.Updates():
			invalidateAll()
		case <-clockClient.Updates():
			invalidateAll()
		case <-resumeUpdates:
			invalidateAll()
		case event := <-client.OutputEvents():
			switch event.Kind {
			case wl.OutputReady:
				if err := addBar(event.Output); err != nil {
					log.Printf("obar: hot-plug %q: %v", event.Output.Snapshot().DisplayName, err)
				}
			case wl.OutputChanged:
				if b, ok := bars[event.Output]; ok {
					b.Destroy()
					delete(bars, event.Output)
				}
				if err := addBar(event.Output); err != nil {
					log.Printf("obar: reconfigure %q: %v", event.Output.Snapshot().DisplayName, err)
				}
			case wl.OutputRemoved:
				if b, ok := bars[event.Output]; ok {
					b.Destroy()
					delete(bars, event.Output)
				}
			}
		case err := <-dispatchErrors:
			log.Fatalf("obar: %v", err)
		case <-signals:
			for _, b := range bars {
				b.Destroy()
			}
			return
		}
	}
}
