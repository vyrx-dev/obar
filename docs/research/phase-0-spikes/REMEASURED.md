# Authoritative Phase 0 spike measurements

All three spikes were rebuilt with the fixed shared spike flake
(`path:$PWD/spikes#<shell>`) and re-measured on 2026-11-09 on the live niri
session (`HDMI-A-1`, 1920x1080). The per-spike `NOTES.md` files still contain the
implementers' first-build notes; the numbers below supersede them.

Runtime versions in the locked shells: Go 1.27.3, GTK 4.24.0,
gtk4-layer-shell 1.3.0, Pango 1.58.2, cairo 1.18.6, gcc 16.x,
wayland 1.26.0, fontconfig, Inter.

| Metric | gotk4 + GTK4 (cairo) | gotk4 + GTK4 (Vulkan) | pure Go + go-wayland | C++ + cairo/Pango |
|---|---|---|---|---|
| First frame | 85.6-103.0 ms | 1.01 s | 13.7 ms | 15.0 ms |
| Idle RSS start / end / peak | 58.5-59.3 MB | 144.8 / 145.0 / 145.0 MB | 8.27 MB | 23.08 MB |
| Idle CPU, 60 s | 0.00 % | 0.00 % | 0.00 % | 0.00 % |
| Idle context switches, 60 s | 0 (three runs) | 1 | 2 | 0 |
| Idle threads | 11-12 | 16-17 | 8 | 2 |
| Five open/close cycles, CPU | 60-80 ms (1.2-1.6 %) | 100 ms (2.0 %) | 40 ms (0.8 %) | 150 ms (3.0 %) |
| Shared libraries (`ldd`) | 108 | 108 | 12 | 44 |
| Binary size | 18.8 MB | 18.8 MB | 3.66 MB | 38,104 B |
| Cold build | 640 s (system shell) | same | 5.42 s | 2.00 s |
| Application lines | 194 | 194 | 150 app + 102 new plumbing + 1,465 adapted wlbar + 751 generated | 149 |

Application lines exclude generated protocol bindings and adapted wlbar plumbing
for Go, and generated protocol files for C++; the GTK figure is all spike code.

Primary files: `measurements/gotk4-cairo-run2.txt` (latest cairo run),
`measurements/gotk4-cairo-run1.txt`, `measurements/gotk4-cairo-baseline.txt`,
`measurements/gotk4-vulkan-current.txt`, `measurements/go-wayland-current.txt`,
`measurements/cpp-cairo-current.txt`. The `measurements/*-pre-wakeup-fix.txt` and
`measurements/gotk4-system-*` files are earlier runs with the thread-leader-only
wakeup metric or the system GTK build; keep them only as history.

## What the idle metric actually is

`idle_context_switches_60s` sums voluntary and nonvoluntary context switches
across every thread in `/proc/<pid>/task/*/status`. The first version of the
harness read `/proc/<pid>/status`, which reports only the thread-group leader;
that undercounted multithreaded Go/GTK processes and was wrong. Context switches
are a wakeup proxy, not a perf counter, and pointer motion can inflate them.

Three saved GTK cairo runs all show 0 context switches. An earlier unsaved run
showed 1,510 while the pointer was active, so the metric is sensitive to pointer
and compositor activity. No spike redraws when idle. All three are effectively
idle; the reliable differentiators are memory, dependencies, first frame and
animation CPU.

## Caveats that affect interpretation

- RSS is `/proc/<pid>/status` `VmRSS` including shared library and driver mappings, not PSS.
  The same method was used for every spike, so the comparison is consistent.
- GTK cairo is the realistic low-memory mode. The default Vulkan renderer costs
  another ~86 MB and about a second of first-frame setup. GTK text quality and
  animation ergonomics were not separately benchmarked.
- GTK prints `first-frame-us` on the first frame-clock tick after `Present()`;
  Go and C++ print it on the first buffer commit. The GTK definition is about one
  frame (16 ms) later, not a different order of magnitude.
- The C++ popup stays mapped with a transparent buffer and an empty input region
  when closed, because niri rejects remapping a layer surface without a fresh
  configure/ack. Its RSS therefore includes a 220x140 buffer; the Go and GTK
  popups are unmapped until opened. The difference is well under 1 MB.
- The pure Go spike vendors wlbar's MIT Wayland plumbing (1,465 lines, an adapted
  subset of wlbar's ~4,843-line `internal/wayland` plus renderer) and a generated
  layer-shell binding (751 lines), and is scale-1 only (no
  fractional-scale/viewporter). Its 150-line application layer is not the whole
  cost of a real bar.
- The pure Go animation uses nearest-neighbour scaling in
  `internal/render/util.go`; GTK/GSK and cairo use filtered rendering. The 40 ms
  cycle number is therefore indicative, not an apples-to-apples smoothness win.
- Pointer click wiring was exercised through the same toggle path as SIGUSR1;
  no pointer-injection tool was installed, so the gesture/pointer binding itself
  was not live-clicked in the GTK and C++ spikes. The pure Go spike used a real
  pointer click through `wlrctl` for the initial functional check.
- First-frame time is measured from process start to the first committed frame
  (or first GTK tick), as printed by the binary, not from compositor frame
  presentation.
- The gotk4 spike is 194 lines, 44 over the Step C 150-line target. The overage
  is CSS, first-frame plumbing and popup setup; it does not change the
  comparison.
- Cold build for GTK was measured in the system `nix-shell` (Go 1.26.10,
  GTK 4.22.4) because the top-level flake was broken at the time. The flake
  build was rebuilt warm afterwards; its cold build is expected to be in the
  same 10-minute class because the cost is gotk4 cgo generation.
- The C++ spike is a lighter cairo/Pango stack, not Noctalia's C++23
  GLES/EGL scene graph. The comparison is "C++ without a toolkit", not
  "Noctalia's shell".
