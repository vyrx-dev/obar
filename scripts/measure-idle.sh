#!/usr/bin/env bash
# Measures obar while idle: RSS, process-wide CPU ticks, reaped child CPU
# ticks, context switches, threads and time to first frame. Run inside the dev
# shell:
#   nix develop --command scripts/measure-idle.sh
set -euo pipefail

if [ -z "${OBAR_WLR_PROTOCOLS:-}" ]; then
  echo "measure-idle: run inside nix develop (OBAR_WLR_PROTOCOLS is unset)" >&2
  exit 1
fi
if [ ! -x ./obar ]; then
  echo "measure-idle: ./obar not found; build it first" >&2
  exit 1
fi
if pgrep -x obar >/dev/null 2>&1; then
  echo "measure-idle: another obar is already running" >&2
  exit 1
fi

interval_seconds=${OBAR_BENCH_INTERVAL:-60}
settle_seconds=${OBAR_BENCH_SETTLE:-12}
log=$(mktemp /tmp/obar-measure.XXXXXX)
pid=""

cleanup() {
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -f "$log"
}
trap cleanup EXIT

./obar >"$log" 2>&1 &
pid=$!

first_frame_us=""
for _ in $(seq 1 200); do
  if ! kill -0 "$pid" 2>/dev/null; then
    echo "measure-idle: obar exited during startup" >&2
    cat "$log" >&2
    exit 1
  fi
  first_frame_us=$(awk -F= '/^first-frame-us=/{print $2; exit}' "$log")
  [ -n "$first_frame_us" ] && break
  sleep 0.05
done
if [ -z "$first_frame_us" ]; then
  echo "measure-idle: no first-frame-us line within 10 s" >&2
  cat "$log" >&2
  exit 1
fi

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
binary_bytes=$(stat -c %s ./obar)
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
echo "binary_bytes=$binary_bytes"
echo "settle_seconds=$settle_seconds"
echo "interval_seconds=$interval_seconds"
echo "wallpaper_warm_logged=$wallpaper_warm_logged"
