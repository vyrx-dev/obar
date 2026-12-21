package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/brightness"
	"github.com/vyrx-dev/obar/internal/clock"
	"github.com/vyrx-dev/obar/internal/ipc"
	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/shellswitch"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wallpaper"
	"github.com/vyrx-dev/obar/internal/wl"
)

// version is overridden at release build time via -ldflags "-X main.version=...".
var version = "0.1.0"

// benchmark cycle timings: Clock -> OSD -> Workspace -> Expanded -> Clock.
// Workspace is armed while OSD is still up so OSD expiry morphs directly into
// the workspace pulse; Expanded is toggled off after the workspace pulse ends.
const (
	benchWorkspaceAt = 1300 * time.Millisecond
	benchExpandAt    = 2000 * time.Millisecond
	benchCollapseAt  = 3200 * time.Millisecond
	benchCycleLength = 3500 * time.Millisecond

	wallpaperChangeTimeout = 25 * time.Second
)

func main() {
	startedAt := time.Now()
	showVersion := flag.Bool("version", false, "print version and exit")
	var switchCommand shellswitch.Flag
	flag.Var(&switchCommand, "switch", "seamlessly switch between obar and opill: toggle (default), obar, or opill")
	configPath := flag.String("config", "", "path to opill config.toml (default: ${XDG_CONFIG_HOME:-~/.config}/opill/config.toml)")
	opacityFlag := flag.String("opacity", "", "override surface opacity: opaque or dim")
	outputFlag := flag.String("output", "", "override target output name (e.g. eDP-1)")
	benchMorph := flag.Duration("bench-morph", 0, "drive synthetic morph cycles for this duration (0 = interactive daemon)")
	benchHz := flag.Int("bench-hz", 60, "pacing rate in Hz for -bench-morph (30-360)")
	pillCommand := registerPillFlags(flag.CommandLine)
	mediaCommand := flag.String("media", "", "control the selected media player: play-pause, next or prev")
	wallCommand := registerWallpaperFlags(flag.CommandLine)
	osdCommand := flag.String("osd", "", "show a brightness OSD on the running pill: brightness <percent 0..100>")
	recordingCommand := flag.String("recording", "", "control screen recording: stop")
	flag.Usage = writeUsage
	flag.Parse()

	setFlags := explicitFlags(os.Args[1:])
	if *showVersion {
		fmt.Println("opill", version)
		return
	}
	if conflict := commandConflict(
		setFlags["pill"], setFlags["media"], setFlags["wall"], setFlags["osd"], setFlags["recording"], setFlags["switch"],
		setFlags["config"], setFlags["opacity"], setFlags["output"], setFlags["bench-morph"], setFlags["bench-hz"],
	); conflict != "" {
		fmt.Fprintf(os.Stderr, "opill: %s\n", conflict)
		os.Exit(2)
	}
	if switchCommand.SetFlag {
		target, err := switchCommand.ResolveTarget(flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "opill: switch: %v\n", err)
			os.Exit(2)
		}
		if _, err := shellswitch.Switch(shellswitch.ShellOpill, target); err != nil {
			fmt.Fprintf(os.Stderr, "opill: switch: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if pillCommand.set {
		action, err := pillCommandFromArgs(pillCommand, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "opill: pill: %v\n", err)
			os.Exit(2)
		}
		os.Exit(runPillCLI(action, os.Stdout, os.Stderr))
	}
	if setFlags["media"] {
		verb, err := mediaCommandFromArgs(*mediaCommand, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "opill: media: %v\n", err)
			os.Exit(2)
		}
		os.Exit(runMediaCLI(verb, os.Stdout, os.Stderr))
	}
	if wallCommand.set {
		verb, arg, err := wallpaperCommandFromArgs(wallCommand, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "opill: wallpaper: %v\n", err)
			os.Exit(2)
		}
		os.Exit(runWallpaperCLI(verb, arg, os.Stdout, os.Stderr))
	}
	if setFlags["osd"] {
		percent, err := osdCommandFromArgs(append([]string{*osdCommand}, flag.Args()...))
		if err != nil {
			fmt.Fprintf(os.Stderr, "opill: osd: %v\n", err)
			os.Exit(2)
		}
		os.Exit(runOSDCLI(percent, os.Stdout, os.Stderr))
	}
	if setFlags["recording"] {
		verb, err := recordingCommandFromArgs(*recordingCommand, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "opill: recording: %v\n", err)
			os.Exit(2)
		}
		os.Exit(runRecordingCLI(verb, os.Stdout, os.Stderr))
	}
	if *benchMorph < 0 {
		fmt.Fprintf(os.Stderr, "opill: -bench-morph must not be negative\n")
		os.Exit(2)
	}
	if *benchHz < 30 || *benchHz > 360 {
		fmt.Fprintf(os.Stderr, "opill: -bench-hz must be between 30 and 360, got %d\n", *benchHz)
		os.Exit(2)
	}
	if *benchMorph == 0 && *benchHz != 60 {
		flag.Usage()
		os.Exit(2)
	}

	if *benchMorph == 0 {
		switchHandle, lockErr := shellswitch.Register(shellswitch.ShellOpill)
		if errors.Is(lockErr, shellswitch.ErrAlreadyRunning) {
			fmt.Fprintf(os.Stderr, "opill: another instance is already running\n")
			os.Exit(1)
		}
		if lockErr != nil {
			log.Printf("opill: session lock: %v", lockErr)
		} else {
			defer switchHandle.Close()
		}
	}

	if *benchMorph == 0 && strings.TrimSpace(*configPath) == "" {
		if _, err := island.EnsureDefaultConfig(""); err != nil {
			log.Printf("opill: seed default config: %v", err)
		}
	}
	cfg, err := island.LoadConfig(*configPath)
	if err != nil {
		if strings.TrimSpace(*configPath) != "" {
			log.Fatalf("opill: load config: %v", err)
		}
		log.Printf("opill: config warning: %v (using defaults)", err)
		cfg = island.DefaultConfig()
	}
	if strings.TrimSpace(*opacityFlag) != "" {
		op := strings.ToLower(strings.TrimSpace(*opacityFlag))
		if op != island.SurfaceOpacityOpaque && op != island.SurfaceOpacityDimmed {
			fmt.Fprintf(os.Stderr, "opill: invalid -opacity %q (want %q or %q)\n", *opacityFlag, island.SurfaceOpacityOpaque, island.SurfaceOpacityDimmed)
			os.Exit(2)
		}
		cfg.SurfaceOpacity = op
	}
	if strings.TrimSpace(*outputFlag) != "" {
		cfg.Output = strings.TrimSpace(*outputFlag)
	}
	theme.SurfaceOpacity.Store(uint32(cfg.ThemeOpacity()))

	var wallpaperManager *wallpaper.Manager
	var wallpaperRoots []string
	var wallpaperStatePath string
	if *benchMorph == 0 {
		wallpaperRoots = resolveWallpaperRoots(cfg.WallpaperDir)
		if path, stateErr := wallpaper.StatePath(); stateErr != nil {
			log.Printf("opill: wallpaper state: %v", stateErr)
		} else {
			wallpaperStatePath = path
		}
		wallpaperManager = wallpaper.NewManager()
		// Closing the manager leaves detached swaybg children running so a
		// shell switch never drops or flickers the desktop wallpaper.
		defer wallpaperManager.Close()
	}

	client, err := wl.Connect()
	if err != nil {
		log.Fatalf("opill: %v", err)
	}
	niriClient := niri.NewClient()
	output, info, err := pickOutput(client, niriClient, cfg.Output)
	if err != nil {
		_ = client.Close()
		log.Fatalf("opill: %v", err)
	}
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	faces, err := loadFaces(scale)
	if err != nil {
		_ = client.Close()
		log.Fatalf("opill: load fonts: %v", err)
	}

	clockClient := clock.New()
	audioClient := audio.New()
	brightnessClient := brightness.New()
	mprisClient := mpris.New()
	if cfg.MediaPlayer != "" {
		mprisClient.Select(cfg.MediaPlayer)
	}
	systemClient := system.NewWithSampling(system.Sampling{Recording: true})

	pointer, pointerErr := wl.NewPointer(client)
	if pointerErr != nil {
		log.Printf("opill: pointer input: %v", pointerErr)
	}

	recordingStops := make(chan struct{}, 1)
	mediaCommands := make(chan string, 8)
	workspaceSteps := make(chan int, 8)
	volumeSteps := make(chan int, 8)
	postSignal := func(ch chan struct{}) {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	callbacks := island.Callbacks{
		OnStopRecording:  func() { postSignal(recordingStops) },
		OnMediaPrev:      func() { postMedia(mediaCommands, "prev") },
		OnMediaPlayPause: func() { postMedia(mediaCommands, "playpause") },
		OnMediaNext:      func() { postMedia(mediaCommands, "next") },
		OnWorkspaceStep: func(notches int) {
			select {
			case workspaceSteps <- notches:
			default:
			}
		},
		OnVolumeStep: func(notches int) {
			select {
			case volumeSteps <- notches:
			default:
			}
		},
	}
	firstFrame := make(chan struct{}, 1)
	onFirstFrame := func() {
		fmt.Printf("first-frame-us=%d\n", time.Since(startedAt).Microseconds())
		if *benchMorph == 0 {
			shellswitch.NotifyReady()
		}
		select {
		case firstFrame <- struct{}{}:
		default:
		}
	}
	instance, err := island.NewWithOptions(client, output, info, faces, callbacks, onFirstFrame, island.Options{
		ExclusiveZone: cfg.ExclusiveZone,
	})
	if err != nil {
		closeClients(clockClient, audioClient, brightnessClient, mprisClient, systemClient, pointer, client)
		log.Fatalf("opill: create surface: %v", err)
	}
	instance.AttachPointer(pointer)
	if *benchMorph > 0 {
		instance.SetExternalPacing(true)
		instance.SetDrawMetrics(true)
		seedBenchState(instance, time.Now())
	}

	var ipcServer *ipc.Server
	var ipcRequests chan ipcRequest
	if *benchMorph == 0 {
		ipcRequests = make(chan ipcRequest, 8)
		socketPath, pathErr := ipc.EnvSocketPath("opill")
		if pathErr != nil {
			log.Printf("opill: ipc: %v", pathErr)
		} else {
			server, listenErr := ipc.Listen(socketPath, ipcListenerHandler(ipcRequests), log.Printf)
			if listenErr != nil {
				log.Printf("opill: ipc: %v", listenErr)
			} else {
				ipcServer = server
			}
		}
		defer ipcServer.Close()
	}

	dispatchErrors := make(chan error, 1)
	dispatchDone := make(chan struct{})
	go func() {
		defer close(dispatchDone)
		for {
			if err := client.Dispatch(); err != nil {
				select {
				case dispatchErrors <- err:
				default:
				}
				return
			}
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)

	outputName := info.DisplayName
	syncWorkspaces := func(now time.Time) {
		var workspaces []niri.Workspace
		if outputName != "" {
			workspaces = niriClient.WorkspacesFor(outputName)
		}
		if len(workspaces) == 0 {
			workspaces = niriClient.WorkspacesAll()
		}
		if len(workspaces) == 0 {
			return
		}
		converted := make([]island.Workspace, len(workspaces))
		for index, workspace := range workspaces {
			converted[index] = island.Workspace{
				ID:      workspace.ID,
				Idx:     workspace.Idx,
				Label:   workspace.Label(),
				Active:  workspace.IsActive,
				Focused: workspace.IsFocused,
				Urgent:  workspace.IsUrgent,
			}
		}
		instance.SetWorkspaces(converted, now)
	}
	syncMedia := func(now time.Time) {
		nowPlaying, ok := mprisClient.NowPlaying()
		state := mprisClient.Snapshot()
		media := island.MediaInfo{Visible: ok}
		if ok {
			media.Title = nowPlaying.Title
			if media.Title == "" {
				media.Title = state.Title
			}
			media.Artist = strings.Join(nowPlaying.Artists, ", ")
			media.Playing = nowPlaying.Playing
			media.Paused = nowPlaying.Paused
		}
		instance.SetMedia(media, now)
	}
	if *benchMorph == 0 {
		now := time.Now()
		syncWorkspaces(now)
		syncMedia(now)
		instance.SetRecording(systemClient.Snapshot().Recording, now)
	}

	brightnessUpdates := brightnessClient.Updates()
	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()
	var recordingFailureOnce sync.Once
	var recordingStopInFlight atomic.Bool
	var recordingWG sync.WaitGroup
	var wallpaperBusy atomic.Bool
	var wallpaperStateFailureOnce sync.Once
	var wallpaperRestoreLogOnce sync.Once

	var benchTicker *time.Ticker
	var benchDeadline *time.Timer
	benchStarted := false
	cycleStart := time.Time{}
	workspaceTriggered, expandedTriggered, collapsedTriggered := false, false, false
	volumeHigh := false

	startBench := func(now time.Time) {
		benchStarted = true
		instance.ResetDrawMetrics()
		cycleStart = now
		workspaceTriggered, expandedTriggered, collapsedTriggered = false, false, false
		volumeHigh = true
		instance.ShowOSD(island.OSDLevel{Kind: island.OSDVolume, Percent: 80}, now)
		benchTicker = time.NewTicker(time.Second / time.Duration(*benchHz))
		benchDeadline = time.NewTimer(*benchMorph)
	}
	driveBenchCycle := func(now time.Time) {
		instance.Advance(now)
		if cycleStart.IsZero() {
			return
		}
		elapsed := now.Sub(cycleStart)
		if elapsed >= benchWorkspaceAt && !workspaceTriggered {
			workspaceTriggered = true
			instance.SetWorkspaces(benchWorkspaces(volumeHigh), now)
		}
		if elapsed >= benchExpandAt && !expandedTriggered {
			expandedTriggered = true
			instance.ToggleExpanded(now)
		}
		if elapsed >= benchCollapseAt && !collapsedTriggered {
			collapsedTriggered = true
			instance.ToggleExpanded(now)
		}
		if elapsed >= benchCycleLength {
			cycleStart = now
			workspaceTriggered, expandedTriggered, collapsedTriggered = false, false, false
			volumeHigh = !volumeHigh
			percent := 80
			if !volumeHigh {
				percent = 20
			}
			instance.ShowOSD(island.OSDLevel{Kind: island.OSDVolume, Percent: percent}, now)
		}
	}

	logRecordingFailure := func(err error) {
		recordingFailureOnce.Do(func() {
			log.Printf("opill: screen recording: %v", err)
		})
	}
	stopRecording := func(ctx context.Context) error {
		return system.StopOrRunRecording(ctx, nil)
	}
	handleIPCRequest := func(request ipcRequest) {
		switch request.kind {
		case ipcKindPill:
			now := time.Now()
			switch request.verb {
			case "toggle":
				if instance.ToggleExpanded(now) {
					request.reply <- "ok expanded"
				} else {
					request.reply <- "ok collapsed"
				}
			case "expand":
				instance.SetExpanded(true, now)
				request.reply <- "ok expanded"
			case "collapse":
				instance.SetExpanded(false, now)
				request.reply <- "ok collapsed"
			default:
				request.reply <- fmt.Sprintf("error unknown pill command %q (want toggle, expand or collapse)", request.verb)
			}
		case ipcKindMedia:
			if !mprisClient.Snapshot().Visible {
				request.reply <- "error no media player"
				return
			}
			verb := request.verb
			go func() {
				var err error
				switch verb {
				case "play-pause":
					err = mprisClient.PlayPause()
				case "next":
					err = mprisClient.Next()
				case "prev":
					err = mprisClient.Previous()
				default:
					request.reply <- fmt.Sprintf("error unknown media command %q (want play-pause, next or prev)", verb)
					return
				}
				if err != nil {
					if errors.Is(err, mpris.ErrNoPlayer) {
						request.reply <- "error no media player"
					} else {
						request.reply <- "error " + err.Error()
					}
					return
				}
				request.reply <- "ok " + verb
			}()
		case ipcKindWallpaper:
			if wallpaperManager == nil {
				request.reply <- "error wallpaper unavailable"
				return
			}
			if !wallpaperBusy.CompareAndSwap(false, true) {
				request.reply <- "error busy"
				return
			}
			outputs := allNamedOutputs(client)
			verb, arg := request.verb, request.arg
			go func() {
				defer wallpaperBusy.Store(false)
				roots := wallpaperRoots
				if len(roots) == 0 {
					roots = resolveWallpaperRoots(cfg.WallpaperDir)
				}
				ctx, cancel := context.WithTimeout(runCtx, wallpaperChangeTimeout)
				defer cancel()
				result, err := wallpaper.Change(ctx, wallpaperManager, roots, wallpaperStatePath, outputs, verb, arg)
				if err != nil {
					request.reply <- "error " + err.Error()
					return
				}
				if result.StateErr != nil {
					wallpaperStateFailureOnce.Do(func() {
						log.Printf("opill: wallpaper state: %v", result.StateErr)
					})
				}
				request.reply <- "ok " + result.Path
			}()
		case ipcKindOSD:
			instance.ShowOSD(island.OSDLevel{Kind: island.OSDBrightness, Percent: request.percent}, time.Now())
			request.reply <- fmt.Sprintf("ok brightness %d", request.percent)
		case ipcKindRecording:
			if request.verb != "stop" {
				request.reply <- fmt.Sprintf("error unknown recording command %q (want stop)", request.verb)
				return
			}
			request.reply <- requestRecordingStop(runCtx, system.IsRecording, &recordingStopInFlight, &recordingWG, stopRecording, logRecordingFailure)
		default:
			request.reply <- "error unknown command"
		}
	}

	outputEvents := client.OutputEvents()
	exiting := false
	for !exiting {
		var marcoC <-chan time.Time
		if benchTicker != nil {
			marcoC = benchTicker.C
		}
		var deadlineC <-chan time.Time
		if benchDeadline != nil {
			deadlineC = benchDeadline.C
		}
		select {
		case <-signals:
			exiting = true
		case err := <-dispatchErrors:
			log.Printf("opill: wayland dispatch: %v", err)
			exiting = true
		case <-firstFrame:
			if *benchMorph > 0 {
				if !benchStarted {
					startBench(time.Now())
				}
			} else if wallpaperManager != nil {
				go func() {
					outputs := allNamedOutputs(client)
					restored, skipped, err := wallpaper.Restore(wallpaperManager, wallpaperRoots, wallpaperStatePath, outputs)
					if skipped {
						wallpaperRestoreLogOnce.Do(func() {
							log.Printf("opill: wallpaper restore: %s is gone or outside the wallpaper directories", restored)
						})
					}
					if err != nil {
						wallpaperRestoreLogOnce.Do(func() {
							log.Printf("opill: wallpaper restore: %v", err)
						})
					}
				}()
			}
		case <-marcoC:
			driveBenchCycle(time.Now())
		case <-deadlineC:
			drawn, frameCallbacks, average, maximum := instance.DrawMetrics()
			fmt.Printf("requested_hz=%d drawn_frames=%d frame_callbacks=%d avg_draw_us=%.1f max_draw_us=%d\n",
				*benchHz, drawn, frameCallbacks, float64(average.Nanoseconds())/1000.0, maximum.Microseconds())
			exiting = true
		case <-instance.Expiries():
			instance.Tick(time.Now())
		case <-clockClient.Updates():
			if *benchMorph == 0 {
				instance.Refresh(time.Now())
			}
		case <-niriClient.Updates():
			if *benchMorph == 0 {
				syncWorkspaces(time.Now())
			}
		case <-mprisClient.Updates():
			if *benchMorph == 0 {
				syncMedia(time.Now())
			}
		case <-audioClient.Updates():
			if *benchMorph == 0 {
				percent, muted, ok := audioClient.Snapshot()
				instance.ObserveOSD(island.OSDLevel{
					Kind:    island.OSDVolume,
					Percent: percent,
					Muted:   muted,
				}, ok, time.Now())
			}
		case percent, ok := <-brightnessUpdates:
			if !ok {
				brightnessUpdates = nil
				continue
			}
			if *benchMorph == 0 {
				instance.ShowOSD(island.OSDLevel{
					Kind:    island.OSDBrightness,
					Percent: percent,
				}, time.Now())
			}
		case <-systemClient.Updates():
			if *benchMorph == 0 {
				instance.SetRecording(systemClient.Snapshot().Recording, time.Now())
			}
		case <-recordingStops:
			if *benchMorph == 0 {
				_ = requestRecordingStop(runCtx, system.IsRecording, &recordingStopInFlight, &recordingWG, stopRecording, logRecordingFailure)
			}
		case command := <-mediaCommands:
			if *benchMorph == 0 {
				runMediaCommand(mprisClient, command)
			}
		case notches := <-workspaceSteps:
			if *benchMorph == 0 {
				workspaces := niriClient.WorkspacesFor(outputName)
				if len(workspaces) == 0 {
					workspaces = niriClient.WorkspacesAll()
				}
				if id, ok := workspaceStepID(workspaces, notches); ok {
					_ = niri.FocusWorkspace(id)
				}
			}
		case notches := <-volumeSteps:
			if *benchMorph == 0 {
				audioClient.StepVolume(-notches)
			}
		case request := <-ipcRequests:
			handleIPCRequest(request)
		case event := <-outputEvents:
			if event.Kind != wl.OutputRemoved || event.Output == nil {
				continue
			}
			removed := event.Output == output || (outputName != "" && event.Output.Snapshot().DisplayName == outputName)
			if !removed {
				continue
			}
			name := outputName
			if name == "" {
				name = event.Output.Snapshot().DisplayName
			}
			log.Printf("opill: selected output %q removed; exiting", name)
			exiting = true
		}
	}

	if benchTicker != nil {
		benchTicker.Stop()
	}
	if benchDeadline != nil {
		benchDeadline.Stop()
	}
	runCancel()
	if ipcServer != nil {
		ipcServer.Close()
	}
	// Close the Wayland socket and join the dispatch goroutine before
	// destroying surface and pointer proxies so an in-flight event can never
	// race with proxy teardown.
	_ = client.Close()
	<-dispatchDone
	instance.Close()
	closeClients(clockClient, audioClient, brightnessClient, mprisClient, systemClient, pointer, nil)
	recordingWG.Wait()
}

func postMedia(ch chan string, command string) {
	select {
	case ch <- command:
	default:
	}
}

func runMediaCommand(client *mpris.Client, command string) {
	var err error
	switch command {
	case "prev":
		err = client.Previous()
	case "next":
		err = client.Next()
	case "playpause":
		err = client.PlayPause()
	}
	if err != nil && err != mpris.ErrNoPlayer {
		log.Printf("opill: media %s: %v", command, err)
	}
}

func closeClients(clockClient *clock.Clock, audioClient *audio.Client, brightnessClient *brightness.Client,
	mprisClient *mpris.Client, systemClient *system.Client, pointer *wl.PointerRouter, client *wl.Client) {
	if clockClient != nil {
		clockClient.Close()
	}
	if audioClient != nil {
		audioClient.Close()
	}
	if brightnessClient != nil {
		brightnessClient.Close()
	}
	if mprisClient != nil {
		mprisClient.Close()
	}
	if systemClient != nil {
		systemClient.Close()
	}
	if pointer != nil {
		pointer.Close()
	}
	if client != nil {
		_ = client.Close()
	}
}

func seedBenchState(instance *island.Island, now time.Time) {
	instance.ObserveOSD(island.OSDLevel{Kind: island.OSDVolume, Percent: 50}, true, now)
	instance.SetWorkspaces(benchWorkspaces(false), now)
}

func benchWorkspaces(high bool) []island.Workspace {
	firstFocused := !high
	return []island.Workspace{
		{ID: 1, Idx: 1, Label: "1", Active: firstFocused, Focused: firstFocused},
		{ID: 2, Idx: 2, Label: "2", Active: !firstFocused, Focused: !firstFocused},
	}
}

func workspaceStepID(workspaces []niri.Workspace, notches int) (uint64, bool) {
	if notches == 0 || len(workspaces) == 0 {
		return 0, false
	}
	active := -1
	for index, workspace := range workspaces {
		if workspace.IsActive {
			active = index
			break
		}
	}
	if active < 0 {
		return 0, false
	}
	next := active + notches
	if next < 0 {
		next = 0
	}
	if next >= len(workspaces) {
		next = len(workspaces) - 1
	}
	if next == active {
		return 0, false
	}
	return workspaces[next].ID, true
}

func resolveWallpaperRoots(configuredDir string) []string {
	if dir := strings.TrimSpace(configuredDir); dir != "" {
		return wallpaper.Resolve([]string{dir})
	}
	return wallpaper.Resolve(nil)
}

func allNamedOutputs(client *wl.Client) []string {
	outputs := client.OutputsSnapshot()
	names := make([]string, 0, len(outputs))
	for _, output := range outputs {
		if output == nil {
			continue
		}
		if name := output.Snapshot().DisplayName; name != "" {
			names = append(names, name)
		}
	}
	return names
}

func pickOutput(client *wl.Client, niriClient *niri.Client, preferred string) (*wl.Output, wl.OutputInfo, error) {
	outputs := client.OutputsSnapshot()
	if len(outputs) == 0 {
		return nil, wl.OutputInfo{}, fmt.Errorf("no outputs found")
	}
	if preferred != "" {
		for _, output := range outputs {
			info := output.Snapshot()
			if strings.EqualFold(info.DisplayName, preferred) {
				return output, info, nil
			}
		}
		log.Printf("opill: preferred output %q not found; falling back to focused output", preferred)
	}
	focused, _ := niriClient.FocusedOutput()
	if focused != "" {
		for _, output := range outputs {
			info := output.Snapshot()
			if info.DisplayName == focused {
				return output, info, nil
			}
		}
	}
	for _, output := range outputs {
		info := output.Snapshot()
		if info.Ready && info.DisplayName != "" {
			return output, info, nil
		}
	}
	return outputs[0], outputs[0].Snapshot(), nil
}

func loadFaces(scale int32) (*render.FaceSet, error) {
	if scale < 1 {
		scale = 1
	}
	type faceKey struct {
		pattern string
		pixels  int32
	}
	loaded := make(map[faceKey]*render.Face)
	load := func(pattern string, size int32) (*render.Face, error) {
		key := faceKey{pattern, size * scale}
		if face := loaded[key]; face != nil {
			return face, nil
		}
		face, err := render.LoadFace(pattern, float64(key.pixels))
		if err == nil {
			loaded[key] = face
		}
		return face, err
	}
	primary, err := load(theme.WorkspaceFontPattern, theme.FontSize)
	if err != nil {
		return nil, fmt.Errorf("load workspace font: %w", err)
	}
	bold, err := load(theme.ModuleFontPattern, theme.FontSize)
	if err != nil {
		log.Printf("opill: clock font: %v (using regular weight)", err)
		bold = nil
	}
	faces := &render.FaceSet{Primary: primary, Bold: bold}
	if fallback, err := load(theme.NerdFontPattern, theme.FontSize); err == nil {
		faces.Fallback = fallback
	} else {
		log.Printf("opill: nerd font fallback: %v", err)
	}
	if icon, err := load(theme.NerdFontPattern, theme.ModuleIconSize); err == nil {
		faces.Icon = icon
	} else {
		log.Printf("opill: module icon font: %v", err)
	}
	if large, err := load(theme.NerdFontPattern, 16); err == nil {
		faces.Large = large
	}
	if title, err := load(theme.ModuleFontPattern, 13); err == nil {
		faces.Title = title
	}
	if small, err := load(theme.WorkspaceFontPattern, 11); err == nil {
		faces.Small = small
	}
	return faces, nil
}
