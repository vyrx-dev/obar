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
	"github.com/vyrx-dev/obar/internal/timer"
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
	mediaCommand := flag.String("media", "", "control the selected media player: play-pause, next, prev or seek <±seconds|percent>")
	wallCommand := registerWallpaperFlags(flag.CommandLine)
	osdCommand := flag.String("osd", "", "show a brightness OSD on the running pill: brightness <percent 0..100>")
	recordingCommand := flag.String("recording", "", "control screen recording: stop")
	timerCommand := flag.String("timer", "", "control the pill timer: open, start <duration>, pause, resume or cancel")
	flag.Usage = writeUsage
	rawArgs := os.Args[1:]
	parseArgs := normalizeMediaSeekArgs(rawArgs)
	os.Args = append([]string{os.Args[0]}, parseArgs...)
	flag.Parse()

	setFlags := explicitFlags(rawArgs)
	if *showVersion {
		fmt.Println("opill", version)
		return
	}
	if conflict := commandConflict(
		setFlags["pill"], setFlags["media"], setFlags["wall"], setFlags["osd"], setFlags["recording"], setFlags["timer"], setFlags["switch"],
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
		verb, arg, err := mediaCommandFromArgs(*mediaCommand, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "opill: media: %v\n", err)
			os.Exit(2)
		}
		os.Exit(runMediaCLI(verb, arg, os.Stdout, os.Stderr))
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
	if setFlags["timer"] {
		verb, arg, err := timerCommandFromArgs(*timerCommand, flag.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "opill: timer: %v\n", err)
			os.Exit(2)
		}
		os.Exit(runTimerCLI(verb, arg, os.Stdout, os.Stderr))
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
	wallpaperConfigDir := cfg.WallpaperDir
	resolveConfiguredRoots := func() []string {
		return resolveWallpaperRoots(wallpaperConfigDir)
	}
	if *benchMorph == 0 {
		wallpaperRoots = resolveConfiguredRoots()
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
	audioClient := audio.NewWithOptions(audio.Options{DisableDeviceTracking: true})
	brightnessClient := brightness.New()
	mprisClient := mpris.New()
	if cfg.MediaPlayer != "" {
		mprisClient.Select(cfg.MediaPlayer)
	}
	var systemClient *system.Client
	if *benchMorph == 0 && cfg.RecordingIndicator {
		systemClient = system.NewWithSampling(system.Sampling{Recording: true})
	}

	pointer, pointerErr := wl.NewPointer(client)
	if pointerErr != nil {
		log.Printf("opill: pointer input: %v", pointerErr)
	}
	keyboard, keyboardErr := wl.NewKeyboard(client)
	if keyboardErr != nil {
		log.Printf("opill: keyboard input: %v", keyboardErr)
	}

	recordingInstanceStops := make(chan recordingStopTarget, 1)
	mediaJobs := make(chan mediaJob, actionQueueSize)
	mediaSeekOutcomes := make(chan mediaSeekOutcome, 16)
	artCoordinator := newMediaArtCoordinator(scale)
	positionMailbox := newMediaPositionMailbox()
	positionSampler := newMediaPositionSampler(mprisClient, mediaWorkerTimeout, positionMailbox.Publish)
	mediaWorker := newMediaWorker(mprisClient, mediaWorkerTimeout, mediaSeekOutcomes)
	positionSampler.SetSeekEpochSource(mediaWorker.SeekEpoch)
	workspaceSteps := make(chan int, 8)
	volumeSteps := make(chan int, 8)
	timerIntents := make(chan timerIntent, actionQueueSize)
	wallpaperApplyRequests := make(chan wallpaperApplyRequest, actionQueueSize)
	wallpaperMutations := make(chan wallpaperMutationResult, 8)
	var wallpaperCoordinator *wallpaperCoordinator
	if *benchMorph == 0 {
		wallpaperCoordinator = newWallpaperCoordinator(wallpaperCoordinatorOptions{
			rootsFn:   resolveConfiguredRoots,
			statePath: wallpaperStatePath,
			scale:     scale,
		})
	}
	var instance *island.Island
	callbacks := island.Callbacks{
		OnStopRecordingInstance: func(pid int, startTicks uint64) {
			select {
			case recordingInstanceStops <- recordingStopTarget{pid: pid, startTicks: startTicks}:
			default:
			}
		},
		OnMediaPrev: func(generation uint64) {
			postMediaJob(mediaJobs, mediaJob{
				kind: mediaJobPrevious, verb: "prev", generation: generation, issuedAt: time.Now(),
				deadline: newMediaJobDeadline(mediaWorkerTimeout),
			})
		},
		OnMediaPlayPause: func(generation uint64) {
			postMediaJob(mediaJobs, mediaJob{
				kind: mediaJobPlayPause, verb: "play-pause", generation: generation, issuedAt: time.Now(),
				deadline: newMediaJobDeadline(mediaWorkerTimeout),
			})
		},
		OnMediaNext: func(generation uint64) {
			postMediaJob(mediaJobs, mediaJob{
				kind: mediaJobNext, verb: "next", generation: generation, issuedAt: time.Now(),
				deadline: newMediaJobDeadline(mediaWorkerTimeout),
			})
		},
		OnMediaSeek: func(position time.Duration, generation, seekOpID uint64) bool {
			positionSampler.Cancel()
			anchor := island.MediaAnchor{}
			if instance != nil {
				anchor = instance.MediaPositionAnchor()
			}
			return postMediaJob(mediaJobs, mediaJob{
				kind: mediaJobSeekAbsolute, verb: "seek", generation: generation, issuedAt: time.Now(),
				seekOpID: seekOpID, anchorEpoch: mediaWorker.SeekEpoch(),
				target: position, anchor: anchor, hasAnchor: anchor.Known,
				deadline: newMediaJobDeadline(mediaWorkerTimeout),
			})
		},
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
		OnTimerPreset: func(duration time.Duration, session, generation uint64) {
			select {
			case timerIntents <- timerIntent{kind: timerIntentPreset, duration: duration, session: session, generation: generation}:
			default:
			}
		},
		OnTimerPause: func(session, generation uint64) {
			select {
			case timerIntents <- timerIntent{kind: timerIntentPause, session: session, generation: generation}:
			default:
			}
		},
		OnTimerResume: func(session, generation uint64) {
			select {
			case timerIntents <- timerIntent{kind: timerIntentResume, session: session, generation: generation}:
			default:
			}
		},
		OnTimerCancel: func(session, generation uint64) {
			select {
			case timerIntents <- timerIntent{kind: timerIntentCancel, session: session, generation: generation}:
			default:
			}
		},
		OnWallpaperApply: func(session, revision, applyID uint64, path string) {
			_ = revision
			request := wallpaperApplyRequest{Session: session, ID: applyID, Path: path}
			select {
			case wallpaperApplyRequests <- request:
			default:
				if instance != nil {
					instance.SetWallpaperApplyResult(session, applyID, "", "wallpaper busy", time.Now())
				}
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
	instance, err = island.NewWithOptions(client, output, info, faces, callbacks, onFirstFrame, island.Options{
		ExclusiveZone: cfg.ExclusiveZone,
		EnabledPanels: island.PanelMaskMedia | island.PanelMaskTimer | island.PanelMaskWallpaper,
	})
	if err != nil {
		closeClients(clockClient, audioClient, brightnessClient, mprisClient, systemClient, pointer, keyboard, client)
		log.Fatalf("opill: create surface: %v", err)
	}
	timerCoord := newTimerCoordinator(instance)
	defer timerCoord.Close()
	var timerWakeFailureOnce sync.Once
	logTimerWakeFailure := func(err error) {
		timerWakeFailureOnce.Do(func() {
			log.Printf("opill: timer: %v", err)
		})
	}
	mediaWorker.SetTimelineRevSource(instance.MediaTimelineRev)
	instance.AttachPointer(pointer)
	instance.AttachKeyboard(keyboard)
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
	var workspaceTracker workspaceStepTracker
	fetchWorkspaces := func() []niri.Workspace {
		var workspaces []niri.Workspace
		if outputName != "" {
			workspaces = niriClient.WorkspacesFor(outputName)
		}
		if len(workspaces) == 0 {
			workspaces = niriClient.WorkspacesAll()
			if focused, ok := niriClient.FocusedOutput(); ok && focused != "" {
				workspaces = restrictWorkspacesToOutput(workspaces, focused)
			}
		}
		return workspaces
	}
	syncWorkspaces := func(now time.Time) {
		workspaces := fetchWorkspaces()
		if len(workspaces) == 0 {
			workspaceTracker.observe(nil)
			instance.SetWorkspaces(nil, now)
			return
		}
		workspaceTracker.observe(workspaces)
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
	mediaSync := newMediaSyncState(instance, artCoordinator, positionSampler)
	syncMedia := func(now time.Time) {
		nowPlaying, ok := mprisClient.NowPlaying()
		mediaSync.SyncMedia(nowPlaying, ok, now)
	}
	if *benchMorph == 0 {
		now := time.Now()
		syncWorkspaces(now)
		syncMedia(now)
		if systemClient != nil {
			instance.SetRecording(recordingStateFromSnapshot(systemClient.Snapshot()), now)
		}
	}

	brightnessUpdates := brightnessClient.Updates()
	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()
	var systemUpdates <-chan struct{}
	if systemClient != nil {
		systemUpdates = systemClient.Updates()
	}
	var workerWG sync.WaitGroup
	focusJobs := make(chan uint64, actionQueueSize)
	workerWG.Add(1)
	go func() {
		defer workerWG.Done()
		mediaWorker.Run(runCtx, mediaJobs)
	}()
	workerWG.Add(1)
	go func() {
		defer workerWG.Done()
		positionSampler.Run(runCtx)
	}()
	startActionWorker(runCtx, focusJobs, func(id uint64) {
		_ = niri.FocusWorkspace(id)
	}, &workerWG)
	var recordingFailureOnce sync.Once
	var recordingStopInFlight atomic.Bool
	var recordingWG sync.WaitGroup
	wallpaperGate := &wallpaperMutationGate{}
	var wallpaperMutationSeq uint64
	var lastAppliedMutationSeq uint64
	var lastPresentedMutationSeq uint64
	var wallpaperMutationWG sync.WaitGroup
	var wallpaperStateFailureOnce sync.Once
	var wallpaperRestoreLogOnce sync.Once
	var wallpaperScanFailureOnce sync.Once
	var wallpaperScanSkipOnce sync.Once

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
		if ipcRequestExpired(request, time.Now()) {
			select {
			case request.reply <- "error timeout":
			default:
			}
			return
		}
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
			case "clock":
				instance.SelectCompactMode(island.ModeClock, now)
				request.reply <- "ok clock"
			case "media":
				if instance.SelectCompactMode(island.ModeMedia, now) {
					request.reply <- "ok media"
				} else {
					request.reply <- "error no playing media"
				}
			case "timer":
				instance.SelectCompactMode(island.ModeTimer, now)
				if err := timerCoord.Reconcile(); err != nil {
					logTimerWakeFailure(err)
				}
				request.reply <- "ok timer"
			case "player":
				instance.SetPanel(island.PanelMedia, now)
				request.reply <- "ok expanded"
			default:
				request.reply <- fmt.Sprintf("error unknown pill command %q", request.verb)
			}
		case ipcKindMedia:
			if !mprisClient.Snapshot().Visible {
				request.reply <- "error no media player"
				return
			}
			generation, ok := nextMediaGeneration(mprisClient)
			if !ok {
				request.reply <- "error no media player"
				return
			}
			if request.verb == "seek" {
				request.seekOpID = island.NextMediaSeekOpID()
			}
			anchor := instance.MediaPositionAnchor()
			job, err := mediaJobForIPC(request, mediaWorkerTimeout, anchor, anchor.Known)
			if err != nil {
				request.reply <- "error " + err.Error()
				return
			}
			job.generation = generation
			job.anchorEpoch = mediaWorker.SeekEpoch()
			if !postMediaJob(mediaJobs, job) {
				request.reply <- "error busy"
			}
		case ipcKindWallpaper:
			if request.verb == "open" {
				instance.SetPanel(island.PanelWallpaper, time.Now())
				name := outputName
				if name == "" {
					name = "wallpaper"
				}
				request.reply <- "ok " + name
				return
			}
			if wallpaperManager == nil {
				request.reply <- "error wallpaper unavailable"
				return
			}
			if !wallpaperGate.tryBegin() {
				request.reply <- "error busy"
				return
			}
			outputs := allNamedOutputs(client)
			if len(outputs) == 0 {
				wallpaperGate.end()
				request.reply <- "error no outputs"
				return
			}
			verb, arg := request.verb, request.arg
			configDir := wallpaperConfigDir
			wallpaperMutationSeq++
			sequence := wallpaperMutationSeq
			reqCopy := request
			wallpaperMutationWG.Add(1)
			go func() {
				defer wallpaperMutationWG.Done()
				ctx, cancel := context.WithTimeout(runCtx, wallpaperChangeTimeout)
				defer cancel()
				roots := resolveWallpaperRoots(configDir)
				var result wallpaper.ChangeResult
				var err error
				if ctx.Err() != nil {
					err = ctx.Err()
				} else {
					result, err = executeWallpaperChange(ctx, wallpaperManager, roots, wallpaperStatePath, outputs, verb, arg)
				}
				mutation := wallpaperMutationResult{
					path:     result.Path,
					previous: result.Previous,
					changed:  result.Changed,
					stateErr: result.StateErr,
					applyErr: err,
					verb:     verb,
					arg:      arg,
					request:  &reqCopy,
					sequence: sequence,
				}
				select {
				case wallpaperMutations <- mutation:
				case <-runCtx.Done():
					wallpaperGate.end()
					reqCopy.reply <- wallpaperApplyBusyReply(ctx.Err())
				}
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
		case ipcKindTimer:
			if request.verb == "open" {
				now := time.Now()
				if instance.Panel() == island.PanelTimer && instance.TimerDone() {
					instance.ClearTimerDone(now)
				}
				instance.SetPanel(island.PanelTimer, now)
				if err := timerCoord.Reconcile(); err != nil {
					logTimerWakeFailure(err)
				}
				request.reply <- "ok open"
				return
			}
			var opErr error
			switch request.verb {
			case "start":
				duration, err := timer.ParseDuration(request.arg)
				if err != nil {
					request.reply <- "error " + err.Error()
					return
				}
				opErr = timerCoord.Start(duration)
			case "pause":
				opErr = timerCoord.Pause()
			case "resume":
				opErr = timerCoord.Resume()
			case "cancel":
				opErr = timerCoord.Cancel()
			default:
				request.reply <- fmt.Sprintf("error unknown timer command %q", request.verb)
				return
			}
			if opErr != nil {
				request.reply <- "error " + opErr.Error()
				return
			}
			request.reply <- "ok " + request.verb
		default:
			request.reply <- "error unknown command"
		}
	}

	handleWallpaperMutationResult := func(result wallpaperMutationResult) {
		now := time.Now()
		if result.stateErr != nil {
			wallpaperStateFailureOnce.Do(func() {
				log.Printf("opill: wallpaper state: %v", result.stateErr)
			})
		}
		if result.applyErr != nil {
			if result.interactive {
				instance.SetWallpaperApplyResult(result.session, result.applyID, "", conciseWallpaperError(result.applyErr), now)
			}
			if result.request != nil {
				result.request.reply <- "error " + conciseWallpaperError(result.applyErr)
			}
			wallpaperGate.end()
			return
		}
		if result.sequence >= lastAppliedMutationSeq {
			lastAppliedMutationSeq = result.sequence
			if wallpaperCoordinator != nil {
				wallpaperCoordinator.NoteApplied(result.path)
			}
		}
		demand := instance.WallpaperDemand()
		if demand.Open && demand.Session != 0 && result.sequence >= lastPresentedMutationSeq {
			lastPresentedMutationSeq = result.sequence
			instance.SetWallpaperActive(demand.Session, result.path)
			if wallpaperCoordinator != nil {
				wallpaperCoordinator.EnsureSource(demand.Session, result.path)
			}
		}
		if result.interactive {
			instance.CompleteWallpaperApply(result.session, result.applyID, result.path, "", now)
		}
		if result.request != nil {
			result.request.reply <- "ok " + result.path
		}
		wallpaperGate.end()
	}

	dispatchInteractiveWallpaperApply := func(request wallpaperApplyRequest) {
		now := time.Now()
		item, ok, message := validateInteractiveWallpaperRequest(instance, request)
		if !ok {
			if message != "" {
				instance.SetWallpaperApplyResult(request.Session, request.ID, "", message, now)
			}
			return
		}
		if !wallpaperGate.tryBegin() {
			instance.SetWallpaperApplyResult(request.Session, request.ID, "", "wallpaper busy", now)
			return
		}
		if wallpaperManager == nil {
			wallpaperGate.end()
			instance.SetWallpaperApplyResult(request.Session, request.ID, "", "wallpaper unavailable", now)
			return
		}
		outputs := allNamedOutputs(client)
		configDir := wallpaperConfigDir
		wallpaperMutationSeq++
		sequence := wallpaperMutationSeq
		wallpaperMutationWG.Add(1)
		go func() {
			defer wallpaperMutationWG.Done()
			roots := resolveWallpaperRoots(configDir)
			applyErr, stateErr := executeInteractiveWallpaperApply(wallpaperManager, wallpaperStatePath, outputs, request.Path, roots, item.Size, item.ModTime)
			mutation := wallpaperMutationResult{
				interactive: true,
				session:     request.Session,
				applyID:     request.ID,
				path:        request.Path,
				applyErr:    applyErr,
				stateErr:    stateErr,
				sequence:    sequence,
			}
			select {
			case wallpaperMutations <- mutation:
			case <-runCtx.Done():
				wallpaperGate.end()
			}
		}()
	}

	handleWallpaperUpdate := func(update wallpaperUpdate) {
		switch update.kind {
		case wallpaperUpdateScan:
			active := update.rememberedPath
			if wallpaperCoordinator != nil {
				active = wallpaperCoordinator.ActivePath(update.rememberedPath)
			}
			if !instance.SetWallpaperFiles(update.session, update.files, active, update.err) {
				return
			}
			if update.skipped > 0 {
				wallpaperScanSkipOnce.Do(func() {
					log.Printf("opill: wallpaper scan skipped %d files (unreadable or over 24 MP)", update.skipped)
				})
			}
			if update.err != nil {
				wallpaperScanFailureOnce.Do(func() {
					log.Printf("opill: wallpaper scan: %v", update.err)
				})
			}
		case wallpaperUpdatePreview:
			instance.SetWallpaperPreview(update.session, update.revision, update.key, update.preview, update.failed)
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
		case <-instance.MediaViewChanges():
			if *benchMorph == 0 {
				mediaSync.OnViewChange(time.Now())
			}
		case <-instance.TimerViewChanges():
			if *benchMorph == 0 {
				if err := timerCoord.Reconcile(); err != nil {
					logTimerWakeFailure(err)
				}
			}
		case <-timerCoord.Wake():
			if *benchMorph == 0 {
				if err := timerCoord.OnWake(); err != nil {
					logTimerWakeFailure(err)
				}
			}
		case intent := <-timerIntents:
			if *benchMorph == 0 {
				if err := timerCoord.HandleIntent(intent); err != nil &&
					!errors.Is(err, errTimerStale) && !errors.Is(err, errTimerIdle) &&
					!errors.Is(err, errTimerActive) && !errors.Is(err, errTimerNotRunning) &&
					!errors.Is(err, errTimerNotPaused) {
					logTimerWakeFailure(err)
				}
			}
		case <-artCoordinator.Wake():
			if *benchMorph == 0 {
				mediaSync.OnArtworkWake(time.Now())
			}
		case <-positionMailbox.Wake():
			if *benchMorph == 0 {
				if result, ok := positionMailbox.Take(); ok {
					instance.ApplyMediaPosition(result.position, result.request.generation,
						result.request.session, result.seekEpoch, result.request.startedAt, result.sampledAt, time.Now())
				}
			}
		case outcome := <-mediaSeekOutcomes:
			if *benchMorph == 0 {
				now := time.Now()
				if outcome.err != nil {
					if isSeekJob(outcome.kind) && instance.FailMediaSeek(outcome.generation, outcome.seekOpID, now) {
						mediaSync.ResyncTimeline(now)
					}
					continue
				}
				instance.ApplyMediaInteraction(outcome.generation, outcome.issuedAt, now)
				if isSeekJob(outcome.kind) {
					instance.CompleteMediaSeek(outcome.generation, outcome.seekOpID, outcome.seekEpoch, outcome.target, outcome.hasTarget, outcome.dispatchedAt, now)
				}
			}
		case <-clockClient.Updates():
			if *benchMorph == 0 {
				instance.Refresh(time.Now())
			}
		case <-niriClient.Updates():
			if *benchMorph == 0 {
				syncWorkspaces(time.Now())
			}
		case <-mprisClient.CardUpdates():
			if *benchMorph == 0 {
				syncMedia(time.Now())
			}
		case <-mprisClient.Seeked():
			if *benchMorph == 0 {
				now := time.Now()
				syncMedia(now)
				if position, at, ok := mprisClient.LastSeek(); ok {
					if nowPlaying, have := mediaSync.Installed(); have {
						intentAt := mediaWorker.SeekedIntentTime(nowPlaying.TrackGeneration, position, at)
						if instance.ApplyMediaSeekedWithIntent(nowPlaying.TrackGeneration, position, at, intentAt, now) {
							positionSampler.Cancel()
						}
					}
				}
			}
		case <-mprisClient.Reselections():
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
		case <-systemUpdates:
			if *benchMorph == 0 && systemClient != nil {
				instance.SetRecording(recordingStateFromSnapshot(systemClient.Snapshot()), time.Now())
			}
		case target := <-recordingInstanceStops:
			if *benchMorph == 0 {
				target := target
				probe := func() (bool, error) {
					return system.RecordingIdentityMatches(target.pid, target.startTicks), nil
				}
				targetStop := func(ctx context.Context) error {
					return system.StopOrRunRecordingTarget(ctx, target.pid, target.startTicks)
				}
				_ = requestRecordingStop(runCtx, probe, &recordingStopInFlight, &recordingWG, targetStop, logRecordingFailure)
			}
		case notches := <-workspaceSteps:
			if *benchMorph == 0 {
				workspaces := fetchWorkspaces()
				_, _ = workspaceTracker.step(workspaces, notches, time.Now(), func(id uint64) bool {
					return postAction(focusJobs, id)
				})
			}
		case notches := <-volumeSteps:
			if *benchMorph == 0 {
				audioClient.StepVolume(-notches)
			}
		case request := <-ipcRequests:
			handleIPCRequest(request)
		case <-instance.WallpaperViewChanges():
			if *benchMorph == 0 && wallpaperCoordinator != nil {
				wallpaperCoordinator.Reconcile(instance.WallpaperDemand())
			}
		case <-wallpaperCoordinator.Wake():
			if *benchMorph == 0 && wallpaperCoordinator != nil {
				for {
					update, ok := wallpaperCoordinator.TakeUpdate()
					if !ok {
						break
					}
					handleWallpaperUpdate(update)
				}
			}
		case <-wallpaperCoordinator.Retired():
			if *benchMorph == 0 && wallpaperCoordinator != nil {
				wallpaperCoordinator.Reconcile(instance.WallpaperDemand())
			}
		case request := <-wallpaperApplyRequests:
			if *benchMorph == 0 {
				dispatchInteractiveWallpaperApply(request)
			}
		case result := <-wallpaperMutations:
			if *benchMorph == 0 {
				handleWallpaperMutationResult(result)
			}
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
	timerCoord.Close()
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
	if wallpaperCoordinator != nil {
		wallpaperCoordinator.Close()
	}
	artCoordinator.Close()
	close(mediaJobs)
	close(focusJobs)
	workerWG.Wait()
	wallpaperMutationWG.Wait()
	closeClients(clockClient, audioClient, brightnessClient, mprisClient, systemClient, pointer, keyboard, nil)
	recordingWG.Wait()
}

const actionQueueSize = 8

// postAction enqueues a job without blocking the caller when the worker queue
// is full.
func postAction[T any](jobs chan<- T, job T) bool {
	select {
	case jobs <- job:
		return true
	default:
		return false
	}
}

// startActionWorker runs a single goroutine that drains jobs until ctx is
// canceled or jobs is closed.
func startActionWorker[T any](ctx context.Context, jobs <-chan T, handle func(T), wg *sync.WaitGroup) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			select {
			case <-ctx.Done():
				return
			case job, ok := <-jobs:
				if !ok {
					return
				}
				handle(job)
			}
		}
	}()
}

func recordingStateFromSnapshot(snapshot system.Snapshot) island.RecordingState {
	info := snapshot.RecordingInfo
	state := island.RecordingState{
		Active:     snapshot.Recording,
		PID:        info.PID,
		StartTicks: info.StartTicks,
	}
	if snapshot.Recording && info.StartKnown {
		state.StartBoot = info.StartBoot
		state.StartKnown = true
	}
	return state
}

func closeClients(clockClient *clock.Clock, audioClient *audio.Client, brightnessClient *brightness.Client,
	mprisClient *mpris.Client, systemClient *system.Client, pointer *wl.PointerRouter, keyboard *wl.KeyboardRouter, client *wl.Client) {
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
	if keyboard != nil {
		keyboard.Close()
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

const workspaceStepTTL = 500 * time.Millisecond

func restrictWorkspacesToOutput(workspaces []niri.Workspace, output string) []niri.Workspace {
	if output == "" {
		return workspaces
	}
	filtered := make([]niri.Workspace, 0, len(workspaces))
	for _, workspace := range workspaces {
		if workspace.Output == output {
			filtered = append(filtered, workspace)
		}
	}
	return filtered
}

// workspaceSelectionID applies the shared focused-first selection rule used by
// both observation and stepping: the focused workspace, else the first active
// one.
func workspaceSelectionID(workspaces []niri.Workspace) (uint64, bool) {
	for _, workspace := range workspaces {
		if workspace.IsFocused {
			return workspace.ID, true
		}
	}
	for _, workspace := range workspaces {
		if workspace.IsActive {
			return workspace.ID, true
		}
	}
	return 0, false
}

func workspaceOutputGroup(workspaces []niri.Workspace) string {
	if id, ok := workspaceSelectionID(workspaces); ok {
		for _, workspace := range workspaces {
			if workspace.ID == id {
				return workspace.Output
			}
		}
	}
	if len(workspaces) > 0 {
		return workspaces[0].Output
	}
	return ""
}

func workspaceHasID(workspaces []niri.Workspace, id uint64) bool {
	for _, workspace := range workspaces {
		if workspace.ID == id {
			return true
		}
	}
	return false
}

func workspaceStepIDFrom(workspaces []niri.Workspace, startID uint64, notches int) (uint64, bool) {
	if notches == 0 || len(workspaces) == 0 {
		return 0, false
	}
	start := -1
	for index, workspace := range workspaces {
		if workspace.ID == startID {
			start = index
			break
		}
	}
	if start < 0 {
		return 0, false
	}
	next := start + notches
	if next < 0 {
		next = 0
	}
	if next >= len(workspaces) {
		next = len(workspaces) - 1
	}
	if next == start {
		return 0, false
	}
	return workspaces[next].ID, true
}

// workspaceStepTracker remembers the last active workspace Niri reported and
// the accepted pending target queue so rapid scroll notches advance smoothly
// across intermediate Niri acknowledgements without losing steps. Pending
// steps are cleared when the observed output group changes or the snapshot
// becomes empty.
type workspaceStepTracker struct {
	group          string
	groupKnown     bool
	lastObservedID uint64
	observed       bool
	pending        []uint64
	pendingAt      time.Time
}

func (t *workspaceStepTracker) clearPending() {
	t.pending = t.pending[:0]
	t.pendingAt = time.Time{}
}

func (t *workspaceStepTracker) hasPending() bool {
	return len(t.pending) > 0
}

func (t *workspaceStepTracker) observe(workspaces []niri.Workspace) {
	if len(workspaces) == 0 {
		t.clearPending()
		t.group = ""
		t.groupKnown = false
		t.lastObservedID = 0
		t.observed = false
		return
	}
	group := workspaceOutputGroup(workspaces)
	if !t.groupKnown || group != t.group {
		t.clearPending()
		t.group = group
		t.groupKnown = true
		t.lastObservedID = 0
		t.observed = false
	}
	activeID, ok := workspaceSelectionID(workspaces)
	if !ok {
		t.clearPending()
		t.lastObservedID = 0
		t.observed = false
		return
	}
	if !t.observed {
		t.lastObservedID = activeID
		t.observed = true
		t.clearPending()
		return
	}
	if activeID == t.lastObservedID {
		return
	}
	t.lastObservedID = activeID
	for index, id := range t.pending {
		if id == activeID {
			remaining := copy(t.pending, t.pending[index+1:])
			t.pending = t.pending[:remaining]
			if remaining == 0 {
				t.pendingAt = time.Time{}
			}
			return
		}
	}
	// External focus change outside our queued targets resets optimistic state.
	t.clearPending()
}

func (t *workspaceStepTracker) step(workspaces []niri.Workspace, notches int, now time.Time, enqueue func(uint64) bool) (uint64, bool) {
	if len(workspaces) == 0 {
		t.observe(nil)
		return 0, false
	}
	if notches == 0 {
		return 0, false
	}
	activeID, ok := workspaceSelectionID(workspaces)
	if !ok {
		t.observe(workspaces)
		return 0, false
	}
	t.observe(workspaces)

	startID := activeID
	if len(t.pending) > 0 {
		lastTarget := t.pending[len(t.pending)-1]
		switch {
		case now.Sub(t.pendingAt) >= workspaceStepTTL:
			t.clearPending()
		case !workspaceHasID(workspaces, lastTarget):
			t.clearPending()
		default:
			startID = lastTarget
		}
	}
	nextID, ok := workspaceStepIDFrom(workspaces, startID, notches)
	if !ok {
		return 0, false
	}
	if enqueue != nil && !enqueue(nextID) {
		return 0, false
	}
	t.pending = append(t.pending, nextID)
	t.pendingAt = now
	return nextID, true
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
