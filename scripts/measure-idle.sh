#!/usr/bin/env bash
# Self-contained idle benchmark for obar.
#
# Runs with one command from the repository root on any Linux Wayland session:
#   ./scripts/measure-idle.sh
#
# What it handles automatically:
#   1. Builds ./cmd/obar into a temporary directory (or uses OBAR_BIN if set).
#   2. Isolates XDG_CONFIG_HOME, XDG_CACHE_HOME and XDG_DATA_HOME in a temp
#      directory so your real ~/.config/obar and ~/.cache/obar are untouched.
#      It also points obar at an empty temp wallpaper directory unless
#      OBAR_BENCH_ARGS already selects one, so a large ~/Pictures/Wallpapers
#      tree never leaks ImageMagick scan work into the idle window.
#   3. Refuses to run if another obar process is already live so your running
#      session is never disturbed.
#   4. Waits for first-frame-us + settle period, then measures a 60-second
#      idle window: PSS, RSS, process-wide CPU %, child CPU ticks, context
#      switches, thread count, FDs, and binary size.
#   5. Cleans up the temporary binary and XDG directories on exit.
#
# Optional environment overrides:
#   OBAR_BIN=/path/to/obar    Measure an existing binary instead of building.
#   OBAR_BENCH_SETTLE=12      Seconds to wait after first frame (default: 12).
#   OBAR_BENCH_INTERVAL=60    Idle measurement window in seconds (default: 60).
#   OBAR_BENCH_ARGS=""        Whitespace-separated extra flags passed to obar
#                             (e.g. "-position top"). Use --wallpaper-dir PATH
#                             instead when a path contains spaces; --wallpaper-dir
#                             takes precedence over OBAR_BENCH_ARGS.
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: ./scripts/measure-idle.sh [--bin PATH] [--settle SEC] [--interval SEC] [--wallpaper-dir PATH] [--help]

Self-contained idle memory and CPU benchmark for obar.
Automatically builds obar into a temporary directory (unless --bin or OBAR_BIN
is provided), isolates XDG config/cache/data and the wallpaper directory so
~/.config/obar and ~/Pictures/Wallpapers are untouched, measures a 60-second
idle window, prints a readable summary plus key=value metrics, and cleans up on
exit.

Options:
  --bin PATH            Measure an already-built obar binary instead of compiling
  --settle SEC          Settle time after first frame in seconds (default: 12)
  --interval SEC        Idle measurement window in seconds (default: 60)
  --wallpaper-dir PATH  Wallpaper directory to scan instead of the empty temp dir
                        (takes precedence over OBAR_BENCH_ARGS; supports spaces)
  -h, --help            Show this help text
EOF
}

bin_override=${OBAR_BIN:-}
interval_seconds=${OBAR_BENCH_INTERVAL:-60}
settle_seconds=${OBAR_BENCH_SETTLE:-12}
wallpaper_dir=""

while [ "$#" -gt 0 ]; do
  case "$1" in
    --bin)
      [ "$#" -ge 2 ] || { echo "measure-idle: --bin requires a path" >&2; exit 2; }
      bin_override=$2
      shift 2
      ;;
    --settle)
      [ "$#" -ge 2 ] || { echo "measure-idle: --settle requires seconds" >&2; exit 2; }
      settle_seconds=$2
      shift 2
      ;;
    --interval)
      [ "$#" -ge 2 ] || { echo "measure-idle: --interval requires seconds" >&2; exit 2; }
      interval_seconds=$2
      shift 2
      ;;
    --wallpaper-dir)
      [ "$#" -ge 2 ] || { echo "measure-idle: --wallpaper-dir requires a path" >&2; exit 2; }
      wallpaper_dir=$2
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "measure-idle: unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo_root=$(cd "$script_dir/.." && pwd)

if [ -z "${WAYLAND_DISPLAY:-}" ]; then
  echo "measure-idle: WAYLAND_DISPLAY is unset; run inside an active Wayland session" >&2
  exit 1
fi

if pgrep -x obar >/dev/null 2>&1; then
  echo "measure-idle: another obar is already running; stop it first so idle measurements are clean" >&2
  exit 1
fi

tmp_dir=$(mktemp -d /tmp/obar-measure.XXXXXX)
log="$tmp_dir/obar.log"
pid=""

cleanup() {
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf "$tmp_dir"
}
trap cleanup EXIT

has_c_compiler() {
  if [ -n "${CC:-}" ]; then
    command -v "$CC" >/dev/null 2>&1
    return
  fi
  command -v cc >/dev/null 2>&1 || command -v gcc >/dev/null 2>&1 || command -v clang >/dev/null 2>&1
}

has_build_toolchain() {
  command -v go >/dev/null 2>&1 \
    && has_c_compiler \
    && command -v pkg-config >/dev/null 2>&1 \
    && pkg-config --exists freetype2 xkbcommon
}

missing_build_deps() {
  local missing=()
  command -v go >/dev/null 2>&1 || missing+=("go")
  has_c_compiler || missing+=("${CC:-cc}")
  if ! command -v pkg-config >/dev/null 2>&1; then
    missing+=("pkg-config")
  else
    pkg-config --exists freetype2 || missing+=("freetype2")
    pkg-config --exists xkbcommon || missing+=("xkbcommon")
  fi
  printf '%s' "${missing[*]}"
}

if [ -n "$bin_override" ]; then
  if [ ! -x "$bin_override" ]; then
    echo "measure-idle: binary is not executable: $bin_override" >&2
    exit 1
  fi
  obar_bin=$bin_override
else
  obar_bin="$tmp_dir/obar"
  if has_build_toolchain; then
    echo "Building isolated obar binary..." >&2
    (
      cd "$repo_root"
      CGO_ENABLED=1 go build -tags nethttpomithttp2 -trimpath -ldflags="-s -w" -o "$obar_bin" ./cmd/obar
    )
  elif [ -f "$repo_root/flake.nix" ] && command -v nix >/dev/null 2>&1 && [ -z "${IN_NIX_SHELL:-}" ]; then
    echo "Building isolated obar binary via nix develop..." >&2
    (
      cd "$repo_root"
      nix develop "$repo_root" --command env CGO_ENABLED=1 go build -tags nethttpomithttp2 -trimpath -ldflags="-s -w" -o "$obar_bin" ./cmd/obar
    )
  else
    missing=$(missing_build_deps)
    echo "measure-idle: missing build dependencies: ${missing:-unknown} (install dev headers, enter 'nix develop', or pass --bin /path/to/obar)" >&2
    exit 1
  fi
fi

mkdir -p "$tmp_dir/config" "$tmp_dir/cache" "$tmp_dir/data" "$tmp_dir/state" "$tmp_dir/wallpapers"

# has_wallpaper_dir_arg reports whether the extra obar arguments already select
# a wallpaper directory, in either the single-dash or double-dash form.
has_wallpaper_dir_arg() {
  local arg
  for arg in "$@"; do
    case "$arg" in
      -wallpaper-dir|--wallpaper-dir|-wallpaper-dir=*|--wallpaper-dir=*) return 0 ;;
    esac
  done
  return 1
}

# strip_wallpaper_dir_args copies every argument except -wallpaper-dir /
# --wallpaper-dir (and their values) into stripped_args so an explicit
# --wallpaper-dir CLI override replaces any OBAR_BENCH_ARGS wallpaper flag
# instead of accumulating both directories in obar.
strip_wallpaper_dir_args() {
  stripped_args=()
  local skip_next=0 arg
  for arg in "$@"; do
    if [ "$skip_next" -eq 1 ]; then
      skip_next=0
      continue
    fi
    case "$arg" in
      -wallpaper-dir|--wallpaper-dir) skip_next=1 ;;
      -wallpaper-dir=*|--wallpaper-dir=*) ;;
      *) stripped_args+=("$arg") ;;
    esac
  done
}

# Launch with completely isolated XDG state so user config/cache/state are never touched.
read -r -a extra_args <<< "${OBAR_BENCH_ARGS:-}"
obar_args=("${extra_args[@]}")
if [ -n "$wallpaper_dir" ]; then
  strip_wallpaper_dir_args "${extra_args[@]}"
  obar_args=("${stripped_args[@]}" -wallpaper-dir "$wallpaper_dir")
elif [ "${#extra_args[@]}" -eq 0 ] || ! has_wallpaper_dir_arg "${extra_args[@]}"; then
  obar_args=(-wallpaper-dir "$tmp_dir/wallpapers" "${extra_args[@]}")
fi
XDG_CONFIG_HOME="$tmp_dir/config" \
XDG_CACHE_HOME="$tmp_dir/cache" \
XDG_DATA_HOME="$tmp_dir/data" \
XDG_STATE_HOME="$tmp_dir/state" \
  "$obar_bin" "${obar_args[@]}" >"$log" 2>&1 &
pid=$!

first_frame_us=""
for _ in $(seq 1 200); do
  if ! kill -0 "$pid" 2>/dev/null; then
    echo "measure-idle: obar exited during startup" >&2
    cat "$log" >&2
    exit 1
  fi
  first_frame_us=$(awk -F= '/^first-frame-us=/{print $2; exit}' "$log" 2>/dev/null || true)
  [ -n "$first_frame_us" ] && break
  sleep 0.05
done
if [ -z "$first_frame_us" ]; then
  echo "measure-idle: no first-frame-us line within 10 s" >&2
  cat "$log" >&2
  exit 1
fi

echo "First frame in ${first_frame_us} us; settling for ${settle_seconds}s then measuring ${interval_seconds}s idle..." >&2
sleep "$settle_seconds"

read_rss_kb() {
  awk '/^VmRSS:/{print $2; exit}' "/proc/$pid/status" 2>/dev/null || echo 0
}

read_smaps_field_kb() {
  local field=$1
  awk -v key="${field}:" '$1 == key {print $2; exit}' "/proc/$pid/smaps_rollup" 2>/dev/null || echo 0
}

# read_cpu_ticks reads kernel-aggregated process-wide utime+stime from
# /proc/$pid/stat. Splitting after the final ") " keeps process names with
# spaces or parentheses from shifting the field indices; fields 12 and 13
# (0-based 11 and 12 after the split) are utime and stime.
read_cpu_ticks() {
  local stat rest
  local -a fields
  stat=$(cat "/proc/$pid/stat" 2>/dev/null) || { echo 0; return; }
  rest=${stat##*) }
  read -r -a fields <<< "$rest"
  echo $(( ${fields[11]:-0} + ${fields[12]:-0} ))
}

# read_child_cpu_ticks reads reaped child utime+stime (cutime+cstime, fields 14
# and 15 after the ") " split) so child work during the window stays visible.
read_child_cpu_ticks() {
  local stat rest
  local -a fields
  stat=$(cat "/proc/$pid/stat" 2>/dev/null) || { echo 0; return; }
  rest=${stat##*) }
  read -r -a fields <<< "$rest"
  echo $(( ${fields[13]:-0} + ${fields[14]:-0} ))
}

read_threads() {
  find "/proc/$pid/task" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | wc -l
}

read_fds() {
  find "/proc/$pid/fd" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l
}

read_context_switches() {
  local total=0 file voluntary nonvoluntary
  for file in "/proc/$pid/task/"*/status; do
    [ -r "$file" ] || continue
    voluntary=$(awk '/^voluntary_ctxt_switches:/{print $2}' "$file" 2>/dev/null) || continue
    nonvoluntary=$(awk '/^nonvoluntary_ctxt_switches:/{print $2}' "$file" 2>/dev/null) || continue
    total=$((total + voluntary + nonvoluntary))
  done
  echo "$total"
}

clock_ticks=$(getconf CLK_TCK)
rss_kb_start=$(read_rss_kb)
cpu_start=$(read_cpu_ticks)
child_cpu_start=$(read_child_cpu_ticks)
ctxt_start=$(read_context_switches)
threads_start=$(read_threads)

sleep "$interval_seconds"

if ! kill -0 "$pid" 2>/dev/null; then
  echo "measure-idle: obar exited during measurement" >&2
  cat "$log" >&2
  exit 1
fi

rss_kb_end=$(read_rss_kb)
pss_kb=$(read_smaps_field_kb Pss)
pss_anon_kb=$(read_smaps_field_kb Pss_Anon)
pss_file_kb=$(read_smaps_field_kb Pss_File)
pss_shmem_kb=$(read_smaps_field_kb Pss_Shmem)
cpu_end=$(read_cpu_ticks)
child_cpu_end=$(read_child_cpu_ticks)
ctxt_end=$(read_context_switches)
cpu_delta=$((cpu_end - cpu_start))
child_cpu_delta=$((child_cpu_end - child_cpu_start))
ctxt_delta=$((ctxt_end - ctxt_start))
cpu_percent=$(awk -v ticks="$cpu_delta" -v hz="$clock_ticks" -v seconds="$interval_seconds" \
  'BEGIN { printf "%.2f", 100 * ticks / (hz * seconds) }')
rss_mb=$(awk -v kb="$rss_kb_end" 'BEGIN { printf "%.2f", kb / 1024 }')
pss_mb=$(awk -v kb="$pss_kb" 'BEGIN { printf "%.2f", kb / 1024 }')
threads=$(read_threads)
fds=$(read_fds)
binary_bytes=$(stat -c %s "$obar_bin")
wallpaper_warm_logged=0
if grep -q "wallpaper: preview cache warm:" "$log" 2>/dev/null; then
  wallpaper_warm_logged=1
fi

echo "first_frame_us=$first_frame_us"
echo "rss_kb=$rss_kb_end"
echo "rss_mb=$rss_mb"
echo "rss_kb_start=$rss_kb_start"
echo "pss_kb=$pss_kb"
echo "pss_mb=$pss_mb"
echo "pss_anon_kb=$pss_anon_kb"
echo "pss_file_kb=$pss_file_kb"
echo "pss_shmem_kb=$pss_shmem_kb"
echo "cpu_percent=$cpu_percent"
echo "cpu_ticks_60s=$cpu_delta"
echo "child_cpu_ticks_60s=$child_cpu_delta"
echo "context_switches_60s=$ctxt_delta"
echo "threads_start=$threads_start"
echo "threads=$threads"
echo "fds=$fds"
echo "binary_bytes=$binary_bytes"
echo "settle_seconds=$settle_seconds"
echo "interval_seconds=$interval_seconds"
echo "wallpaper_warm_logged=$wallpaper_warm_logged"
