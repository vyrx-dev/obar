#!/usr/bin/env bash
# Measures opill while idle or under synthetic morph load: first frame,
# RSS/PSS, process-wide CPU ticks, child CPU ticks, context switches, threads
# and binary size. Optional OPILL_ARGS drives -bench-morph/-bench-hz runs.
# Run inside the dev shell:
#   nix develop --command scripts/measure-opill.sh
#   OPILL_ARGS="-bench-morph 15s -bench-hz 144" OPILL_BENCH_SETTLE=2 \
#     OPILL_BENCH_INTERVAL=10 nix develop --command scripts/measure-opill.sh
set -euo pipefail

if [ -z "${OBAR_WLR_PROTOCOLS:-}" ]; then
  echo "measure-opill: run inside nix develop (OBAR_WLR_PROTOCOLS is unset)" >&2
  exit 1
fi
if [ ! -x ./opill ]; then
  echo "measure-opill: ./opill not found; build it first (go build -o opill ./cmd/opill)" >&2
  exit 1
fi
if pgrep -x opill >/dev/null 2>&1; then
  echo "measure-opill: another opill is already running" >&2
  exit 1
fi

opill_args=${OPILL_ARGS:-}
extra_args=()
if [ -n "$opill_args" ]; then
  read -r -a extra_args <<< "$opill_args"
fi

# parse_go_duration_seconds parses a positive Go duration (supporting ns, us,
# ms, s, m, h and compound forms like 1m30s or 1500ms) into ceiling whole
# seconds, returning non-zero on invalid formats.
parse_go_duration_seconds() {
  awk -v s="$1" 'BEGIN {
    if (s == "" || s ~ /^-/) exit 1
    total = 0
    while (length(s) > 0) {
      if (!match(s, /^[0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h)/)) exit 1
      tok = substr(s, 1, RLENGTH)
      s = substr(s, RLENGTH + 1)
      match(tok, /^[0-9]+(\.[0-9]+)?/)
      num = substr(tok, 1, RLENGTH) + 0
      unit = substr(tok, RLENGTH + 1)
      if (unit == "ns") total += num / 1e9
      else if (unit == "us" || unit == "µs") total += num / 1e6
      else if (unit == "ms") total += num / 1e3
      else if (unit == "s") total += num
      else if (unit == "m") total += num * 60
      else if (unit == "h") total += num * 3600
      else exit 1
    }
    if (total <= 0) { print 0; exit 0 }
    secs = int(total)
    if (total > secs) secs++
    print secs
  }'
}

# When OPILL_ARGS runs a finite -bench-morph, pick a measurement window that
# fits before opill exits, unless the caller overrides the timings explicitly.
bench_seconds=0
for ((i = 0; i < ${#extra_args[@]}; i++)); do
  arg=${extra_args[i]}
  value=""
  case "$arg" in
    -bench-morph)
      value=${extra_args[$((i + 1))]:-}
      ;;
    -bench-morph=*)
      value=${arg#*=}
      ;;
  esac
  if [ -n "$value" ]; then
    if ! bench_seconds=$(parse_go_duration_seconds "$value"); then
      echo "measure-opill: invalid -bench-morph duration: $value" >&2
      exit 2
    fi
  fi
done
if [ "$bench_seconds" -gt 0 ]; then
  default_settle=1
  default_interval=$((bench_seconds - 2))
  if [ "$default_interval" -lt 1 ]; then
    default_interval=1
  fi
else
  default_settle=12
  default_interval=60
fi
interval_seconds=${OPILL_BENCH_INTERVAL:-$default_interval}
settle_seconds=${OPILL_BENCH_SETTLE:-$default_settle}
log=$(mktemp /tmp/opill-measure.XXXXXX)
pid=""

cleanup() {
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -f "$log"
}
trap cleanup EXIT

./opill "${extra_args[@]}" >"$log" 2>&1 &
pid=$!

first_frame_us=""
for _ in $(seq 1 200); do
  if ! kill -0 "$pid" 2>/dev/null; then
    echo "measure-opill: opill exited during startup" >&2
    cat "$log" >&2
    exit 1
  fi
  first_frame_us=$(awk -F= '/^first-frame-us=/{print $2; exit}' "$log")
  [ -n "$first_frame_us" ] && break
  sleep 0.05
done
if [ -z "$first_frame_us" ]; then
  echo "measure-opill: no first-frame-us line within 10 s" >&2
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
  echo "measure-opill: opill exited during measurement (use a shorter OPILL_BENCH_INTERVAL for -bench-morph runs)" >&2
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
threads=$(read_threads)
binary_bytes=$(stat -c %s ./opill)

if [ "$bench_seconds" -gt 0 ]; then
  # Let the finite -bench-morph run finish cleanly so its frames summary is in
  # the log before the process is reaped; terminate if it hangs past the grace.
  exited=0
  for _ in $(seq 1 $(((bench_seconds + 5) * 20))); do
    if [ ! -r "/proc/$pid/stat" ]; then
      exited=1
      break
    fi
    state=$(awk '{print $3}' "/proc/$pid/stat" 2>/dev/null || true)
    if [ "$state" = "Z" ]; then
      exited=1
      break
    fi
    sleep 0.05
  done
  if [ "$exited" -eq 0 ]; then
    echo "measure-opill: opill did not exit within grace window; terminating" >&2
    kill -KILL "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
    pid=""
    cat "$log" >&2
    exit 1
  fi
  if ! wait "$pid"; then
    echo "measure-opill: opill exited with non-zero status" >&2
    pid=""
    cat "$log" >&2
    exit 1
  fi
  pid=""
fi
cpu_delta=$((cpu_end - cpu_start))
child_cpu_delta=$((child_cpu_end - child_cpu_start))
ctxt_delta=$((ctxt_end - ctxt_start))
cpu_percent=$(awk -v ticks="$cpu_delta" -v hz="$clock_ticks" -v seconds="$interval_seconds" \
  'BEGIN { printf "%.2f", 100 * ticks / (hz * seconds) }')
rss_mb=$(awk -v kb="$rss_kb_end" 'BEGIN { printf "%.2f", kb / 1024 }')
pss_mb=$(awk -v kb="$pss_kb" 'BEGIN { printf "%.2f", kb / 1024 }')
bench_result=$(awk '/^(requested_hz|frames)=/{line=$0} END{print line}' "$log" 2>/dev/null || true)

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
echo "cpu_ticks=$cpu_delta"
echo "child_cpu_ticks=$child_cpu_delta"
echo "context_switches=$ctxt_delta"
if [ "$interval_seconds" = "60" ]; then
  echo "cpu_ticks_60s=$cpu_delta"
  echo "child_cpu_ticks_60s=$child_cpu_delta"
  echo "context_switches_60s=$ctxt_delta"
fi
echo "threads_start=$threads_start"
echo "threads=$threads"
echo "binary_bytes=$binary_bytes"
echo "settle_seconds=$settle_seconds"
echo "interval_seconds=$interval_seconds"
echo "bench_result=$bench_result"
