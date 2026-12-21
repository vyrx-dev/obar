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
mkdir -p "$tmp/config" "$tmp/cache" "$tmp/data" "$tmp/run" "$tmp/tmp" "$tmp/fontcache"
chmod 700 "$tmp/run"

# Resolve the exact pinned Nix font derivations before invoking fontconfig,
# then restrict fontconfig to their directories so captures cannot pick up
# user or host fonts. The development shell exports the pinned directories;
# direct runs resolve them from this flake's locked nixpkgs instead.
inter_font_dir="${OBAR_INTER_FONT_DIR:-}"
nerd_font_dir="${OBAR_NERD_FONT_DIR:-}"
if [ -z "$inter_font_dir" ]; then
  inter_font_dir="$(nix build --no-link --print-out-paths --no-write-lock-file "$repo_root#inter")/share/fonts"
fi
if [ -z "$nerd_font_dir" ]; then
  nerd_font_dir="$(nix build --no-link --print-out-paths --no-write-lock-file "$repo_root#caskaydia-cove")/share/fonts"
fi

validate_font_dir() {
  local label="$1" dir="$2"
  case "$dir" in
    /nix/store/*) ;;
    *)
      echo "render-website: $label font directory is not a Nix store path: ${dir:-<unset>}" >&2
      exit 1
      ;;
  esac
  if [ ! -d "$dir" ]; then
    echo "render-website: $label font directory is missing: $dir" >&2
    exit 1
  fi
}
validate_font_dir Inter "$inter_font_dir"
validate_font_dir "CaskaydiaCove Nerd Font" "$nerd_font_dir"

cat > "$tmp/fonts.conf" <<EOF
<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "fonts.dtd">
<fontconfig>
  <dir>${inter_font_dir}</dir>
  <dir>${nerd_font_dir}</dir>
  <cachedir>${tmp}/fontcache</cachedir>
</fontconfig>
EOF
export FONTCONFIG_FILE="$tmp/fonts.conf"

verify_font_file() {
  local label="$1" font_file="$2" expected_dir="$3"
  case "$font_file" in
    /nix/store/*) ;;
    *)
      echo "render-website: $label did not resolve to a pinned Nix store file: $font_file" >&2
      exit 1
      ;;
  esac
  if [ ! -f "$font_file" ]; then
    echo "render-website: resolved $label font file is missing: $font_file" >&2
    exit 1
  fi
  case "$font_file" in
    "$expected_dir"/*) ;;
    *)
      echo "render-website: $label resolved outside $expected_dir: $font_file" >&2
      exit 1
      ;;
  esac
}

inter_regular="$(fc-match -f '%{file}' 'Inter:weight=regular')"
inter_semibold="$(fc-match -f '%{file}' 'Inter:weight=semibold')"
nerd_semibold="$(fc-match -f '%{file}' 'CaskaydiaCove Nerd Font:weight=semibold')"
verify_font_file "Inter regular" "$inter_regular" "$inter_font_dir"
verify_font_file "Inter semibold" "$inter_semibold" "$inter_font_dir"
verify_font_file "CaskaydiaCove Nerd Font semibold" "$nerd_semibold" "$nerd_font_dir"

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
