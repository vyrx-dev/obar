#pragma once

#include <cstdint>
#include <map>
#include <optional>
#include <string>
#include <vector>

#include "services/tray/tray_state.h"

namespace obar {

// Straight RGBA8 image decoded from a PNG file.
struct DecodedImage {
  int width = 0;
  int height = 0;
  std::vector<std::uint8_t> rgba;
};

// Builds the XDG icon search roots in preference order. Empty inputs are
// ignored; duplicate roots are removed while keeping the first occurrence.
[[nodiscard]] std::vector<std::string> iconSearchRoots(const std::string& data_home,
                                                       const std::string& data_dirs,
                                                       const std::string& home);

// Convenience wrapper reading XDG_DATA_HOME, XDG_DATA_DIRS, and HOME from the
// process environment.
[[nodiscard]] std::vector<std::string> iconSearchRootsFromEnvironment();

// Orders the supported hicolor PNG sizes by distance to icon_size. Ties prefer
// the larger size because downscaling keeps more detail than upscaling.
[[nodiscard]] std::vector<int> preferredIconSizes(int icon_size);

// Resolves an SNI IconName to a PNG path. hicolor is searched first across all
// roots (sizes closest to icon_size first), then other themes are used only as
// a fallback. SVG files are deliberately not considered.
[[nodiscard]] std::optional<std::string>
resolveIconPath(const std::vector<std::string>& roots, const std::string& icon_name, int icon_size);

// Resolves an SNI IconName inside an item-provided IconThemePath. The path
// must be absolute and traversal-free. Direct files win over theme layouts:
// <path>/<icon>.png, <path>/<icon>, then hicolor and plain size/context trees.
[[nodiscard]] std::optional<std::string>
resolveIconThemePath(const std::string& theme_path, const std::string& icon_name, int icon_size);

// Decodes a PNG to straight (non-premultiplied) RGBA8. Returns nullopt for
// unreadable, malformed, or unreasonably large images.
[[nodiscard]] std::optional<DecodedImage> decodePngFile(const std::string& path);

// Resolves and decodes tray icons without touching GL. The cache is keyed by
// item key and invalidated by revision or icon size. Failed lookups are cached
// too so a placeholder item does not hit the filesystem on every frame.
class TrayIconTheme {
public:
  TrayIconTheme();
  explicit TrayIconTheme(std::vector<std::string> roots);

  [[nodiscard]] const TrayIcon* iconFor(const TrayItem& item, int icon_size) const;

  // Drops entries for items that are no longer published or whose revision
  // changed. Call with the current service snapshot before drawing.
  void retain(const std::vector<TrayItem>& items) const;

  [[nodiscard]] std::size_t cachedIconCount() const {
    return cache_.size();
  }

private:
  struct CacheEntry {
    std::uint64_t revision = 0;
    int size = 0;
    std::optional<TrayIcon> icon;
  };

  std::vector<std::string> roots_;
  mutable std::map<std::string, CacheEntry> cache_;
};

} // namespace obar
