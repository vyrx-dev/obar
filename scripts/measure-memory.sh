#!/usr/bin/env bash
set -euo pipefail

pid="${1:?usage: measure-memory.sh <pid>}"
rollup="/proc/${pid}/smaps_rollup"

if [[ ! -r "${rollup}" ]]; then
  printf 'cannot read %s\n' "${rollup}" >&2
  exit 1
fi

awk '
  /^Rss:/ { rss = $2 }
  /^Pss:/ { pss = $2 }
  END { printf "Rss: %d kB\nPss: %d kB\n", rss, pss }
' "${rollup}"
