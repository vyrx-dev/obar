#!/usr/bin/env bash
# Shared Phase 0 spike measurement. Usage:
#   spikes/measure.sh <name> <binary>
# The binary must print `first-frame-us=<microseconds>` after its first commit
# and toggle its popup on SIGUSR1. Results go to stdout and spikes/<name>/measurements.txt.
set -euo pipefail

exec 9>/tmp/obar-spike-measure.lock
flock 9

name=${1:?spike name}
binary=${2:?binary path}
binary=$(readlink -f "$binary")
outdir="spikes/$name"
mkdir -p "$outdir"
log=$(mktemp "/tmp/obar-spike-$name.XXXXXX.log")
result="$outdir/measurements.txt"
clock_ticks=$(getconf CLK_TCK)

"$binary" >"$log" 2>&1 &
pid=$!
cleanup() {
  kill "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
}
trap cleanup EXIT

first_frame_us=""
for _ in $(seq 1 300); do
  if ! kill -0 "$pid" 2>/dev/null; then
    echo "spike died before first frame:" >&2
    cat "$log" >&2
    exit 1
  fi
  first_frame_us=$(grep -m1 '^first-frame-us=' "$log" | cut -d= -f2 || true)
  [ -n "$first_frame_us" ] && break
  sleep 0.02
done
if [ -z "$first_frame_us" ]; then
  echo "no first-frame-us= line within 6s" >&2
  cat "$log" >&2
  exit 1
fi

read_cpu() { awk '{print $14 + $15}' "/proc/$pid/stat"; }
read_rss_kb() { awk '/^VmRSS:/ {print $2}' "/proc/$pid/status"; }
read_threads() { find "/proc/$pid/task" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | wc -l; }
# /proc/<pid>/status reports only the thread-group leader. Sum every thread.
read_context_switches() {
  { cat /proc/"$pid"/task/*/status 2>/dev/null || true; } |
    awk '/^voluntary_ctxt_switches:/ {v += $2} /^nonvoluntary_ctxt_switches:/ {n += $2} END {print v + n}'
}

sleep 4
kill -0 "$pid" 2>/dev/null || { echo "spike died before idle sampling:" >&2; cat "$log" >&2; exit 1; }
rss_start=$(read_rss_kb)
rss_peak=$rss_start
threads_start=$(read_threads)
cpu_start=$(read_cpu)
switch_start=$(read_context_switches)
idle_seconds=60
for _ in $(seq 1 "$idle_seconds"); do
  sleep 1
  kill -0 "$pid" 2>/dev/null || { echo "spike died during idle sampling:" >&2; cat "$log" >&2; exit 1; }
  rss=$(read_rss_kb)
  [ "$rss" -gt "$rss_peak" ] && rss_peak=$rss
done
rss_end=$(read_rss_kb)
threads_end=$(read_threads)
cpu_end=$(read_cpu)
switch_end=$(read_context_switches)
idle_context_switches=$((switch_end - switch_start))
[ "$idle_context_switches" -lt 0 ] && idle_context_switches=0
idle_cpu_percent=$(awk -v d="$((cpu_end - cpu_start))" -v h="$clock_ticks" -v s="$idle_seconds" 'BEGIN {printf "%.2f", (d / h) / s * 100}')

cpu_start=$(read_cpu)
cycles_start=$(date +%s%N)
for _ in $(seq 1 10); do
  kill -USR1 "$pid"
  sleep 0.5
done
cpu_end=$(read_cpu)
cycles_end=$(date +%s%N)
cycle_ms=$(awk -v a="$cycles_start" -v b="$cycles_end" 'BEGIN {printf "%.0f", (b - a) / 1000000}')
cycle_cpu_ms=$(awk -v d="$((cpu_end - cpu_start))" -v h="$clock_ticks" 'BEGIN {printf "%.0f", d / h * 1000}')
cycle_cpu_percent=$(awk -v c="$cycle_cpu_ms" -v w="$cycle_ms" 'BEGIN { if (w > 0) printf "%.1f", c / w * 100; else print 0 }')

libs=$(ldd "$binary" 2>/dev/null | wc -l)
size=$(stat -c%s "$binary")

{
  echo "spike=$name"
  echo "binary=$binary"
  echo "date=$(date -Iseconds)"
  echo "first_frame_us=$first_frame_us"
  echo "idle_rss_start_kb=$rss_start"
  echo "idle_rss_end_kb=$rss_end"
  echo "idle_rss_peak_kb=$rss_peak"
  echo "idle_cpu_percent=$idle_cpu_percent"
  echo "idle_threads_start=$threads_start"
  echo "idle_threads_end=$threads_end"
  echo "idle_context_switches_60s=$idle_context_switches"
  echo "five_cycles_wall_ms=$cycle_ms"
  echo "five_cycles_cpu_ms=$cycle_cpu_ms"
  echo "five_cycles_cpu_percent=$cycle_cpu_percent"
  echo "shared_libraries=$libs"
  echo "binary_bytes=$size"
  echo "log=$log"
} | tee "$result"

runtime_error=$(grep -m1 -iE 'panic|segmentation fault' "$log" || true)
if [ -n "$runtime_error" ]; then
  echo "runtime_error=$runtime_error" | tee -a "$result" >&2
  exit 1
fi
