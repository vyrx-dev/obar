#pragma once

#include <cstddef>
#include <cstdint>
#include <optional>
#include <string>
#include <vector>

namespace obar {

// One StatusNotifierItem IconPixmap entry. The payload is the raw ARGB32 data
// from D-Bus: four bytes per pixel in network byte order (A, R, G, B).
struct TrayPixmap {
  int width = 0;
  int height = 0;
  std::vector<std::uint8_t> argb32;

  [[nodiscard]] bool usable() const;

  [[nodiscard]] bool operator==(const TrayPixmap&) const = default;
};

struct TrayItem {
  std::string key;
  std::string bus_name;
  std::string object_path;
  std::string id;
  std::string title;
  std::string icon_name;
  std::string icon_theme_path;
  std::string status;
  std::vector<TrayPixmap> pixmaps;
  std::uint64_t revision = 0;

  [[nodiscard]] bool operator==(const TrayItem&) const = default;
};

// Decoded, aspect-fit icon ready for the RGBA image renderer.
struct TrayIcon {
  int size = 0;
  std::vector<std::uint8_t> rgba;

  [[nodiscard]] bool valid() const {
    return size > 0 && rgba.size() == static_cast<std::size_t>(size) * size * 4U;
  }
};

// The tray only publishes items that should occupy a slot. StatusNotifierItem
// defines Passive as explicitly hidden by the host; Active and NeedsAttention
// stay visible. An empty or unknown status is kept visible rather than guessed.
[[nodiscard]] bool isTrayItemVisible(const TrayItem& item);

// Compares everything that affects rendering; revision is deliberately ignored
// so the service only bumps it when visible content changes.
[[nodiscard]] bool trayItemContentEqual(const TrayItem& left, const TrayItem& right);

// Returns the largest usable pixmap by area. Invalid dimensions, short payloads,
// and overflow are ignored. Ties keep the first entry.
[[nodiscard]] const TrayPixmap* chooseTrayPixmap(const std::vector<TrayPixmap>& pixmaps);

// Converts ARGB32 network-order bytes (A, R, G, B) to straight RGBA bytes.
// Returns an empty vector when the pixmap is unusable.
[[nodiscard]] std::vector<std::uint8_t> argb32ToRgba(const TrayPixmap& pixmap);

// Aspect-fits straight RGBA pixels into a transparent size x size square using
// nearest-neighbour sampling. The destination is centered.
[[nodiscard]] std::optional<TrayIcon> prepareRgbaIcon(const std::vector<std::uint8_t>& rgba,
                                                      int width, int height, int size);

// Aspect-fits the pixmap into a transparent size x size square using
// nearest-neighbour sampling. The destination is centered.
[[nodiscard]] std::optional<TrayIcon> prepareTrayIcon(const TrayPixmap& pixmap, int size);

} // namespace obar
