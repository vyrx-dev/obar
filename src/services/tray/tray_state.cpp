#include "services/tray/tray_state.h"

#include <algorithm>
#include <cmath>
#include <limits>

namespace obar {

namespace {

std::size_t pixelCount(const TrayPixmap& pixmap) {
  if (pixmap.width <= 0 || pixmap.height <= 0) {
    return 0;
  }
  const std::size_t width = static_cast<std::size_t>(pixmap.width);
  const std::size_t height = static_cast<std::size_t>(pixmap.height);
  if (width > std::numeric_limits<std::size_t>::max() / height) {
    return 0;
  }
  const std::size_t pixels = width * height;
  if (pixels > std::numeric_limits<std::size_t>::max() / 4U) {
    return 0;
  }
  return pixels;
}

} // namespace

bool TrayPixmap::usable() const {
  const std::size_t pixels = pixelCount(*this);
  return pixels > 0 && argb32.size() >= pixels * 4U;
}

bool isTrayItemVisible(const TrayItem& item) {
  // Only the exact SNI Passive value hides an item. Empty or unrecognised
  // status values remain visible so an incomplete property reply cannot make an
  // application silently disappear.
  return item.status != "Passive";
}

bool trayItemContentEqual(const TrayItem& left, const TrayItem& right) {
  return left.key == right.key && left.bus_name == right.bus_name &&
         left.object_path == right.object_path && left.id == right.id &&
         left.title == right.title && left.icon_name == right.icon_name &&
         left.icon_theme_path == right.icon_theme_path && left.status == right.status &&
         left.pixmaps == right.pixmaps;
}

const TrayPixmap* chooseTrayPixmap(const std::vector<TrayPixmap>& pixmaps) {
  const TrayPixmap* best = nullptr;
  std::int64_t best_area = -1;
  for (const TrayPixmap& pixmap : pixmaps) {
    if (!pixmap.usable()) {
      continue;
    }
    const std::int64_t area =
        static_cast<std::int64_t>(pixmap.width) * static_cast<std::int64_t>(pixmap.height);
    if (area > best_area) {
      best_area = area;
      best = &pixmap;
    }
  }
  return best;
}

std::vector<std::uint8_t> argb32ToRgba(const TrayPixmap& pixmap) {
  if (!pixmap.usable()) {
    return {};
  }
  const std::size_t pixels = pixelCount(pixmap);
  std::vector<std::uint8_t> rgba(pixels * 4U);
  for (std::size_t index = 0; index < pixels; ++index) {
    const std::size_t source = index * 4U;
    const std::size_t target = index * 4U;
    rgba[target] = pixmap.argb32[source + 1U];
    rgba[target + 1U] = pixmap.argb32[source + 2U];
    rgba[target + 2U] = pixmap.argb32[source + 3U];
    rgba[target + 3U] = pixmap.argb32[source];
  }
  return rgba;
}

std::optional<TrayIcon> prepareRgbaIcon(const std::vector<std::uint8_t>& rgba, int width,
                                        int height, int size) {
  constexpr int kMaxDimension = 4096;
  if (size <= 0 || size > kMaxDimension || width <= 0 || width > kMaxDimension || height <= 0 ||
      height > kMaxDimension) {
    return std::nullopt;
  }
  const std::size_t pixels = static_cast<std::size_t>(width) * static_cast<std::size_t>(height);
  if (rgba.size() < pixels * 4U) {
    return std::nullopt;
  }

  const double scale =
      std::min(static_cast<double>(size) / width, static_cast<double>(size) / height);
  const int target_width = std::clamp(static_cast<int>(std::lround(width * scale)), 1, size);
  const int target_height = std::clamp(static_cast<int>(std::lround(height * scale)), 1, size);
  const int offset_x = (size - target_width) / 2;
  const int offset_y = (size - target_height) / 2;

  TrayIcon icon;
  icon.size = size;
  icon.rgba.assign(static_cast<std::size_t>(size) * size * 4U, 0);

  for (int y = 0; y < target_height; ++y) {
    const int source_y = static_cast<int>((static_cast<std::int64_t>(y) * height) / target_height);
    for (int x = 0; x < target_width; ++x) {
      const int source_x = static_cast<int>((static_cast<std::int64_t>(x) * width) / target_width);
      const std::size_t source = (static_cast<std::size_t>(source_y) * width + source_x) * 4U;
      const std::size_t target =
          (static_cast<std::size_t>(offset_y + y) * size + offset_x + x) * 4U;
      icon.rgba[target] = rgba[source];
      icon.rgba[target + 1U] = rgba[source + 1U];
      icon.rgba[target + 2U] = rgba[source + 2U];
      icon.rgba[target + 3U] = rgba[source + 3U];
    }
  }
  return icon;
}

std::optional<TrayIcon> prepareTrayIcon(const TrayPixmap& pixmap, int size) {
  if (size <= 0 || !pixmap.usable()) {
    return std::nullopt;
  }
  return prepareRgbaIcon(argb32ToRgba(pixmap), pixmap.width, pixmap.height, size);
}

} // namespace obar
