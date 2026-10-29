#include "services/tray/tray_icon_theme.h"

#include <png.h>

#include <algorithm>
#include <cstdlib>
#include <filesystem>
#include <iterator>
#include <string_view>
#include <system_error>
#include <utility>

namespace obar {

namespace {

constexpr int kSupportedIconSizes[] = {16, 22, 24, 32, 48, 64, 128};
constexpr int kMaxDecodedDimension = 2048;

constexpr const char* kIconContexts[] = {
    "status",    "apps",          "devices", "actions",     "categories", "places",
    "mimetypes", "notifications", "panel",   "preferences", "emblems",
};

std::vector<std::string> splitColonList(const std::string& value) {
  std::vector<std::string> entries;
  std::size_t start = 0;
  while (start <= value.size()) {
    const std::size_t end = value.find(':', start);
    const std::string entry =
        value.substr(start, end == std::string::npos ? std::string::npos : end - start);
    if (!entry.empty()) {
      entries.push_back(entry);
    }
    if (end == std::string::npos) {
      break;
    }
    start = end + 1;
  }
  return entries;
}

void appendUniqueRoot(std::vector<std::string>& roots, std::string path) {
  while (path.size() > 1 && path.back() == '/') {
    path.pop_back();
  }
  if (path.empty() || path == "/") {
    return;
  }
  if (std::find(roots.begin(), roots.end(), path) == roots.end()) {
    roots.push_back(std::move(path));
  }
}

bool isSafeIconName(const std::string& icon_name) {
  if (icon_name.empty() || icon_name == "." || icon_name == "..") {
    return false;
  }
  return icon_name.find('/') == std::string::npos && icon_name.find('\\') == std::string::npos &&
         icon_name.find('\0') == std::string::npos;
}

bool isSafeIconThemePath(const std::string& path) {
  constexpr std::size_t kMaxPathLength = 4096;
  if (path.empty() || path.size() > kMaxPathLength || path.front() != '/' ||
      path.find('\0') != std::string::npos || path.find('\\') != std::string::npos) {
    return false;
  }

  std::size_t start = 0;
  while (start <= path.size()) {
    const std::size_t end = path.find('/', start);
    const std::string_view component = std::string_view(path).substr(
        start, end == std::string::npos ? std::string::npos : end - start);
    if (component == "..") {
      return false;
    }
    if (end == std::string::npos) {
      break;
    }
    start = end + 1;
  }
  return true;
}

std::string pngFileName(const std::string& icon_name) {
  constexpr std::string_view suffix = ".png";
  if (icon_name.size() >= suffix.size() &&
      icon_name.compare(icon_name.size() - suffix.size(), suffix.size(), suffix) == 0) {
    return icon_name;
  }
  return icon_name + ".png";
}

bool isRegularFile(const std::filesystem::path& path) {
  std::error_code error;
  return std::filesystem::is_regular_file(path, error);
}

bool isDirectory(const std::filesystem::path& path) {
  std::error_code error;
  return std::filesystem::is_directory(path, error);
}

std::optional<std::string> findInTheme(const std::filesystem::path& theme_path,
                                       const std::string& file_name,
                                       const std::vector<int>& sizes) {
  for (const int size : sizes) {
    const std::filesystem::path size_path =
        theme_path / (std::to_string(size) + "x" + std::to_string(size));
    if (!isDirectory(size_path)) {
      continue;
    }

    const std::filesystem::path direct = size_path / file_name;
    if (isRegularFile(direct)) {
      return direct.string();
    }
    for (const char* context : kIconContexts) {
      const std::filesystem::path candidate = size_path / context / file_name;
      if (isRegularFile(candidate)) {
        return candidate.string();
      }
    }
  }
  return std::nullopt;
}

std::vector<std::string> themeNames(const std::filesystem::path& root) {
  std::vector<std::string> themes;
  std::error_code error;
  for (std::filesystem::directory_iterator iterator(root, error), end; !error && iterator != end;
       iterator.increment(error)) {
    if (!iterator->is_directory(error) || error) {
      error.clear();
      continue;
    }
    const std::string name = iterator->path().filename().string();
    if (!name.empty() && name != "hicolor") {
      themes.push_back(name);
    }
  }
  std::sort(themes.begin(), themes.end());
  return themes;
}

} // namespace

std::vector<std::string> iconSearchRoots(const std::string& data_home, const std::string& data_dirs,
                                         const std::string& home) {
  std::vector<std::string> roots;

  const std::string effective_data_home =
      data_home.empty() && !home.empty() ? home + "/.local/share" : data_home;
  if (!effective_data_home.empty()) {
    appendUniqueRoot(roots, effective_data_home + "/icons");
  }

  for (const std::string& data_dir : splitColonList(data_dirs)) {
    appendUniqueRoot(roots, data_dir + "/icons");
  }

  if (!home.empty()) {
    appendUniqueRoot(roots, home + "/.icons");
  }
  appendUniqueRoot(roots, "/run/current-system/sw/share/icons");
  appendUniqueRoot(roots, "/usr/share/icons");
  return roots;
}

std::vector<std::string> iconSearchRootsFromEnvironment() {
  const char* data_home = std::getenv("XDG_DATA_HOME");
  const char* data_dirs = std::getenv("XDG_DATA_DIRS");
  const char* home = std::getenv("HOME");
  return iconSearchRoots(data_home != nullptr ? data_home : "",
                         data_dirs != nullptr ? data_dirs : "", home != nullptr ? home : "");
}

std::vector<int> preferredIconSizes(int icon_size) {
  const int target = std::max(1, icon_size);
  std::vector<int> sizes(std::begin(kSupportedIconSizes), std::end(kSupportedIconSizes));
  std::sort(sizes.begin(), sizes.end(), [target](int left, int right) {
    const int left_distance = std::abs(left - target);
    const int right_distance = std::abs(right - target);
    if (left_distance != right_distance) {
      return left_distance < right_distance;
    }
    return left > right;
  });
  return sizes;
}

std::optional<std::string> resolveIconPath(const std::vector<std::string>& roots,
                                           const std::string& icon_name, int icon_size) {
  if (roots.empty() || !isSafeIconName(icon_name)) {
    return std::nullopt;
  }

  const std::string file_name = pngFileName(icon_name);
  const std::vector<int> sizes = preferredIconSizes(icon_size);

  // hicolor is preferred across every root before any other theme is tried.
  for (const int size : sizes) {
    const std::string directory = std::to_string(size) + "x" + std::to_string(size);
    for (const std::string& root : roots) {
      const std::filesystem::path theme_path = std::filesystem::path(root) / "hicolor";
      if (!isDirectory(theme_path)) {
        continue;
      }
      const std::filesystem::path size_path = theme_path / directory;
      if (!isDirectory(size_path)) {
        continue;
      }
      const std::filesystem::path direct = size_path / file_name;
      if (isRegularFile(direct)) {
        return direct.string();
      }
      for (const char* context : kIconContexts) {
        const std::filesystem::path candidate = size_path / context / file_name;
        if (isRegularFile(candidate)) {
          return candidate.string();
        }
      }
    }
  }

  // Fallback themes are only consulted when hicolor has no PNG at any size.
  for (const std::string& root : roots) {
    const std::filesystem::path root_path(root);
    if (!isDirectory(root_path)) {
      continue;
    }
    for (const std::string& theme : themeNames(root_path)) {
      const std::filesystem::path theme_path = root_path / theme;
      if (const std::optional<std::string> path = findInTheme(theme_path, file_name, sizes)) {
        return path;
      }
    }
  }
  return std::nullopt;
}

std::optional<std::string> resolveIconThemePath(const std::string& theme_path,
                                                const std::string& icon_name, int icon_size) {
  if (!isSafeIconThemePath(theme_path) || !isSafeIconName(icon_name)) {
    return std::nullopt;
  }

  const std::filesystem::path base(theme_path);
  if (!isDirectory(base)) {
    return std::nullopt;
  }

  const std::string file_name = pngFileName(icon_name);
  const std::filesystem::path direct = base / file_name;
  if (isRegularFile(direct)) {
    return direct.string();
  }
  if (file_name != icon_name) {
    const std::filesystem::path exact = base / icon_name;
    if (isRegularFile(exact)) {
      return exact.string();
    }
  }

  const std::vector<int> sizes = preferredIconSizes(icon_size);
  // Some items point at a theme root that contains hicolor; others point
  // straight at a theme directory (or hicolor itself) with size directories.
  if (const std::optional<std::string> path = findInTheme(base / "hicolor", file_name, sizes)) {
    return path;
  }
  return findInTheme(base, file_name, sizes);
}

std::optional<DecodedImage> decodePngFile(const std::string& path) {
  if (path.empty()) {
    return std::nullopt;
  }

  png_image image{};
  image.version = PNG_IMAGE_VERSION;
  if (png_image_begin_read_from_file(&image, path.c_str()) == 0) {
    return std::nullopt;
  }

  if (image.width == 0 || image.height == 0 || image.width > kMaxDecodedDimension ||
      image.height > kMaxDecodedDimension) {
    png_image_free(&image);
    return std::nullopt;
  }

  image.format = PNG_FORMAT_RGBA;
  std::vector<std::uint8_t> rgba(PNG_IMAGE_SIZE(image));
  if (png_image_finish_read(&image, nullptr, rgba.data(), 0, nullptr) == 0) {
    png_image_free(&image);
    return std::nullopt;
  }

  DecodedImage decoded;
  decoded.width = static_cast<int>(image.width);
  decoded.height = static_cast<int>(image.height);
  decoded.rgba = std::move(rgba);
  png_image_free(&image);
  return decoded;
}

TrayIconTheme::TrayIconTheme() : roots_(iconSearchRootsFromEnvironment()) {}

TrayIconTheme::TrayIconTheme(std::vector<std::string> roots) : roots_(std::move(roots)) {}

const TrayIcon* TrayIconTheme::iconFor(const TrayItem& item, int icon_size) const {
  if (icon_size <= 0) {
    return nullptr;
  }

  const auto cached = cache_.find(item.key);
  if (cached != cache_.end() && cached->second.revision == item.revision &&
      cached->second.size == icon_size) {
    return cached->second.icon ? &*cached->second.icon : nullptr;
  }

  std::optional<TrayIcon> icon;
  if (const TrayPixmap* pixmap = chooseTrayPixmap(item.pixmaps); pixmap != nullptr) {
    icon = prepareTrayIcon(*pixmap, icon_size);
  } else if (!item.icon_name.empty()) {
    std::optional<std::string> path;
    if (!item.icon_theme_path.empty()) {
      path = resolveIconThemePath(item.icon_theme_path, item.icon_name, icon_size);
    }
    if (!path) {
      path = resolveIconPath(roots_, item.icon_name, icon_size);
    }
    if (path) {
      if (const std::optional<DecodedImage> decoded = decodePngFile(*path)) {
        icon = prepareRgbaIcon(decoded->rgba, decoded->width, decoded->height, icon_size);
      }
    }
  }

  CacheEntry entry;
  entry.revision = item.revision;
  entry.size = icon_size;
  entry.icon = std::move(icon);
  const auto [iterator, inserted] = cache_.insert_or_assign(item.key, std::move(entry));
  (void)inserted;
  return iterator->second.icon ? &*iterator->second.icon : nullptr;
}

void TrayIconTheme::retain(const std::vector<TrayItem>& items) const {
  for (auto iterator = cache_.begin(); iterator != cache_.end();) {
    const auto item =
        std::find_if(items.begin(), items.end(), [&iterator](const TrayItem& candidate) {
          return candidate.key == iterator->first;
        });
    if (item == items.end() || item->revision != iterator->second.revision) {
      iterator = cache_.erase(iterator);
    } else {
      ++iterator;
    }
  }
}

} // namespace obar
