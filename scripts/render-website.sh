#!/usr/bin/env bash
# Render the deterministic native website captures and social preview.
#
# Usage: scripts/render-website.sh [OUTPUT_DIR]
# OUTPUT_DIR defaults to website/assets. The script writes
# OUTPUT_DIR/screenshots/*.png, OUTPUT_DIR/screenshots/manifest.json and
# OUTPUT_DIR/obar-og.png using isolated XDG paths, UTC and the pinned fonts
# provided by the Nix development shell.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out_dir="${1:-$repo_root/website/assets}"
case "$out_dir" in
  /*) ;;
  *) out_dir="$repo_root/$out_dir" ;;
esac
mkdir -p "$out_dir"

tmp="$(mktemp -d "${TMPDIR:-/tmp}/obar-website-capture.XXXXXX")"
cleanup() {
  chmod -R u+w "$tmp" 2>/dev/null || true
  rm -rf "$tmp" 2>/dev/null || true
}
trap cleanup EXIT
mkdir -p "$tmp/config" "$tmp/cache" "$tmp/data" "$tmp/run" "$tmp/tmp"
chmod 700 "$tmp/run"

# Keep the Go toolchain's shared module and build caches while isolating the
# capture process from user configuration, cached data and runtime state.
gopath_before="$(go env GOPATH)"
gomodcache_before="$(go env GOMODCACHE)"
gocache_before="$(go env GOCACHE)"

export XDG_CONFIG_HOME="$tmp/config"
export XDG_CACHE_HOME="$tmp/cache"
export XDG_DATA_HOME="$tmp/data"
export XDG_RUNTIME_DIR="$tmp/run"
export TMPDIR="$tmp/tmp"
export GOPATH="$gopath_before"
export GOMODCACHE="$gomodcache_before"
export GOCACHE="$gocache_before"
export TZ=UTC
export LC_ALL=C
export LANG=C
export WEBSITE_CAPTURE_OUT="$out_dir"

cd "$repo_root"

go test -tags websitecapture -count=1 \
  ./internal/websitecapture ./internal/bar ./internal/osd ./internal/notify ./internal/island
go test -tags websitecapture -count=1 -run '^TestWebsiteCaptures$' ./cmd/obar
