package main

import (
	"fmt"
	"image"
	"io"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/screenshot"
	"github.com/vyrx-dev/obar/internal/wl"
)

// screenshotMode is the verb behind `obar --screenshot`.
type screenshotMode int

const (
	screenshotOutput screenshotMode = iota
	screenshotAll
	screenshotRegion
	screenshotAnnotate
)

// parseScreenshotMode accepts the four documented names. An empty value is the
// bare flag, which defaults to a region selection.
func parseScreenshotMode(value string) (screenshotMode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "region":
		return screenshotRegion, nil
	case "output":
		return screenshotOutput, nil
	case "all":
		return screenshotAll, nil
	case "annotate":
		return screenshotAnnotate, nil
	default:
		return screenshotRegion, fmt.Errorf("unknown screenshot mode %q (want output, all, region or annotate)", value)
	}
}

// normalizeScreenshotArgs lets `--screenshot` stand alone. Go's flag package
// cannot model an optional value, so a bare flag is rewritten to the documented
// region default before parsing. A following mode word is left for flag.Parse.
func normalizeScreenshotArgs(args []string) []string {
	normalized := make([]string, 0, len(args)+1)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--screenshot" || arg == "-screenshot" {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				normalized = append(normalized, arg+"=region")
				continue
			}
		}
		normalized = append(normalized, arg)
	}
	return normalized
}

// runScreenshotCommand performs one capture and exits. It never starts the bar:
// the only surfaces it creates are the region overlay's.
func runScreenshotCommand(mode screenshotMode, stdout, stderr io.Writer) int {
	if mode == screenshotAnnotate {
		fmt.Fprintln(stderr, "obar: screenshot: the drawing toolbar is the next stage; selecting a region")
	}

	directory, err := screenshot.ScreenshotDirectory()
	if err != nil {
		fmt.Fprintf(stderr, "obar: screenshot: %v\n", err)
		return 1
	}

	client, err := wl.Connect()
	if err != nil {
		fmt.Fprintf(stderr, "obar: screenshot: %v\n", err)
		return 1
	}
	defer client.Close()

	targets := readyOutputs(client)
	if len(targets) == 0 {
		fmt.Fprintln(stderr, "obar: screenshot: no outputs ready")
		return 1
	}

	switch mode {
	case screenshotOutput:
		output, ok := screenshotFocusedOutput(targets)
		if !ok {
			fmt.Fprintln(stderr, "obar: screenshot: no focused output and more than one output connected")
			return 1
		}
		path, saveErr := captureAndSave(client, output, directory, "", stderr)
		if saveErr != nil {
			fmt.Fprintf(stderr, "obar: screenshot: %v\n", saveErr)
			return 1
		}
		fmt.Fprintln(stdout, path)
		return 0
	case screenshotAll:
		result := saveAllOutputs(client, targets, directory, stderr)
		for _, path := range result.Paths {
			fmt.Fprintln(stdout, path)
		}
		if result.Err != nil {
			fmt.Fprintf(stderr, "obar: screenshot: %v\n", result.Err)
			return 1
		}
		return 0
	default:
		output, ok := screenshotFocusedOutput(targets)
		if !ok {
			fmt.Fprintln(stderr, "obar: screenshot: no focused output and more than one output connected")
			return 1
		}
		path, canceled, regionErr := captureRegion(client, output, directory, stderr)
		if regionErr != nil {
			fmt.Fprintf(stderr, "obar: screenshot: %v\n", regionErr)
			return 1
		}
		if canceled {
			return 0
		}
		// Ctrl+C copies without writing a file, so there is no path to print.
		if path != "" {
			fmt.Fprintln(stdout, path)
		}
		return 0
	}
}

// readyOutputs keeps only outputs with a connector name and a settled mode.
func readyOutputs(client *wl.Client) []*wl.Output {
	outputs := client.OutputsSnapshot()
	ready := make([]*wl.Output, 0, len(outputs))
	for _, output := range outputs {
		info := output.Snapshot()
		if info.Ready && info.DisplayName != "" && info.Width > 0 && info.Height > 0 {
			ready = append(ready, output)
		}
	}
	sort.Slice(ready, func(i, j int) bool {
		return ready[i].Snapshot().DisplayName < ready[j].Snapshot().DisplayName
	})
	return ready
}

// screenshotFocusedOutput reuses the bar's resolver: niri's focused output,
// then the last pointer-entered output (none in this one-shot process), then
// the sole output.
func screenshotFocusedOutput(outputs []*wl.Output) (*wl.Output, bool) {
	names := make([]string, 0, len(outputs))
	byName := make(map[string]*wl.Output, len(outputs))
	for _, output := range outputs {
		name := output.Snapshot().DisplayName
		names = append(names, name)
		byName[name] = output
	}
	focused, _ := niri.FocusedOutputName()
	name, ok := resolveOutput(names, focused, "", fallbackSoleOutput)
	if !ok {
		return nil, false
	}
	return byName[name], true
}

// captureAndSave encodes once, writes the PNG, then hands the same bytes to the
// optional clipboard child. A missing wl-copy is reported once and the file
// still stays.
func captureAndSave(client *wl.Client, output *wl.Output, directory, nameSuffix string, stderr io.Writer) (string, error) {
	img, err := screenshot.CaptureOutput(client, output)
	if err != nil {
		return "", err
	}
	png, err := screenshot.EncodePNG(img)
	if err != nil {
		return "", err
	}
	name := screenshot.FileName(time.Now(), nameSuffix)
	path, err := screenshot.WritePNG(directory, name, png)
	if err != nil {
		return "", err
	}
	if clipboardErr := screenshot.CopyToClipboard(exec.LookPath, png); clipboardErr != nil {
		fmt.Fprintf(stderr, "obar: screenshot: %v; saved to %s\n", clipboardErr, path)
	}
	return path, nil
}

// saveAllOutputs captures every output once. Each image is saved under its
// connector name so two captures in the same second do not collide.
func saveAllOutputs(client *wl.Client, outputs []*wl.Output, directory string, stderr io.Writer) screenshot.SaveAllResult {
	byName := make(map[string]*wl.Output, len(outputs))
	names := make([]string, 0, len(outputs))
	for _, output := range outputs {
		name := output.Snapshot().DisplayName
		names = append(names, name)
		byName[name] = output
	}
	warned := false
	return screenshot.SaveAll(
		names,
		func(name string) (*image.RGBA, error) {
			return screenshot.CaptureOutput(client, byName[name])
		},
		func(name string, img *image.RGBA) (string, error) {
			png, err := screenshot.EncodePNG(img)
			if err != nil {
				return "", err
			}
			path, err := screenshot.WritePNG(directory, screenshot.FileName(time.Now(), name), png)
			if err != nil {
				return "", err
			}
			if !warned {
				if clipboardErr := screenshot.CopyToClipboard(exec.LookPath, png); clipboardErr != nil {
					warned = true
					fmt.Fprintf(stderr, "obar: screenshot: %v; images saved without clipboard\n", clipboardErr)
				}
			}
			return path, nil
		},
	)
}
