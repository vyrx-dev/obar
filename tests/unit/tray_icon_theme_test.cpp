#include <png.h>

#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <filesystem>
#include <string>
#include <vector>

#include "services/tray/tray_icon_theme.h"
#include "services/tray/tray_state.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

class TempDirectory {
public:
  TempDirectory() {
    std::string pattern =
        (std::filesystem::temp_directory_path() / "obar-tray-icon-theme-XXXXXX").string();
    std::vector<char> buffer(pattern.begin(), pattern.end());
    buffer.push_back('\0');
    char* created = mkdtemp(buffer.data());
    if (created != nullptr) {
      path_ = created;
    }
  }

  ~TempDirectory() {
    std::error_code error;
    if (!path_.empty()) {
      std::filesystem::remove_all(path_, error);
    }
  }

  TempDirectory(const TempDirectory&) = delete;
  TempDirectory& operator=(const TempDirectory&) = delete;

  [[nodiscard]] const std::filesystem::path& path() const {
    return path_;
  }

  bool makeFile(const std::string& relative) const {
    const std::filesystem::path target = path_ / relative;
    std::error_code error;
    std::filesystem::create_directories(target.parent_path(), error);
    if (error) {
      return false;
    }
    std::FILE* file = std::fopen(target.c_str(), "wb");
    if (file == nullptr) {
      return false;
    }
    std::fclose(file);
    return true;
  }

  bool writePng(const std::string& relative, std::uint8_t red, std::uint8_t green,
                std::uint8_t blue, std::uint8_t alpha) const {
    const std::filesystem::path target = path_ / relative;
    std::error_code error;
    std::filesystem::create_directories(target.parent_path(), error);
    if (error) {
      return false;
    }

    std::FILE* file = std::fopen(target.c_str(), "wb");
    if (file == nullptr) {
      return false;
    }

    png_structp png = png_create_write_struct(PNG_LIBPNG_VER_STRING, nullptr, nullptr, nullptr);
    png_infop info = png != nullptr ? png_create_info_struct(png) : nullptr;
    if (png == nullptr || info == nullptr) {
      if (png != nullptr) {
        png_destroy_write_struct(&png, nullptr);
      }
      std::fclose(file);
      return false;
    }

    if (setjmp(png_jmpbuf(png)) != 0) {
      png_destroy_write_struct(&png, &info);
      std::fclose(file);
      return false;
    }

    constexpr int kSize = 2;
    png_init_io(png, file);
    png_set_IHDR(png, info, kSize, kSize, 8, PNG_COLOR_TYPE_RGBA, PNG_INTERLACE_NONE,
                 PNG_COMPRESSION_TYPE_DEFAULT, PNG_FILTER_TYPE_DEFAULT);
    png_write_info(png, info);

    std::vector<std::uint8_t> row(kSize * 4);
    for (int x = 0; x < kSize; ++x) {
      row[static_cast<std::size_t>(x) * 4U] = red;
      row[static_cast<std::size_t>(x) * 4U + 1U] = green;
      row[static_cast<std::size_t>(x) * 4U + 2U] = blue;
      row[static_cast<std::size_t>(x) * 4U + 3U] = alpha;
    }
    for (int y = 0; y < kSize; ++y) {
      png_write_row(png, row.data());
    }
    png_write_end(png, nullptr);
    png_destroy_write_struct(&png, &info);
    std::fclose(file);
    return true;
  }

private:
  std::filesystem::path path_;
};

obar::TrayItem itemWithIcon(const std::string& key, std::uint64_t revision,
                            const std::string& icon_name, const std::string& icon_theme_path = "") {
  obar::TrayItem item;
  item.key = key;
  item.revision = revision;
  item.icon_name = icon_name;
  item.icon_theme_path = icon_theme_path;
  item.status = "Active";
  return item;
}

} // namespace

int main() {
  {
    const std::vector<std::string> roots =
        obar::iconSearchRoots("/data/home", "/usr/share:/opt/share", "/home/user");
    const std::vector<std::string> expected = {"/data/home/icons", "/usr/share/icons",
                                               "/opt/share/icons", "/home/user/.icons",
                                               "/run/current-system/sw/share/icons"};
    expect(roots == expected, "XDG icon roots keep preference order and deduplicate");
  }

  {
    const std::vector<std::string> roots = obar::iconSearchRoots("", "", "/home/user");
    expect(!roots.empty() && roots.front() == "/home/user/.local/share/icons",
           "empty XDG_DATA_HOME falls back to ~/.local/share/icons");
  }

  {
    const std::vector<int> sizes = obar::preferredIconSizes(12);
    expect(!sizes.empty() && sizes.front() == 16, "size 12 prefers the 16px PNG");
    expect(!sizes.empty() && sizes.back() == 128, "unused large sizes are still ordered last");
    const std::vector<int> exact = obar::preferredIconSizes(24);
    expect(!exact.empty() && exact.front() == 24, "exact size is preferred");
    const std::vector<int> tie = obar::preferredIconSizes(40);
    expect(!tie.empty() && tie.front() == 48, "size ties prefer the larger PNG");
  }

  TempDirectory temporary;
  expect(!temporary.path().empty(), "temporary icon directory was created");
  if (temporary.path().empty()) {
    return 1;
  }

  const std::filesystem::path root_a = temporary.path() / "icons-a";
  const std::filesystem::path root_b = temporary.path() / "icons-b";
  const std::filesystem::path root_c = temporary.path() / "icons-c";

  expect(temporary.writePng("icons-a/hicolor/16x16/status/blueman-tray.png", 255, 0, 0, 255),
         "wrote the 16px hicolor icon");
  expect(temporary.writePng("icons-a/hicolor/48x48/status/blueman-tray.png", 0, 0, 255, 255),
         "wrote the 48px hicolor icon");
  expect(temporary.writePng("icons-b/hicolor/24x24/status/blueman-tray.png", 0, 255, 0, 255),
         "wrote the 24px hicolor icon");
  expect(temporary.writePng("icons-a/hicolor/16x16/status/other.png", 255, 255, 0, 255),
         "wrote a second hicolor icon");
  expect(temporary.writePng("icons-c/Papirus/24x24/status/other.png", 0, 255, 255, 255),
         "wrote a fallback-theme icon");
  expect(temporary.writePng("icons-a/hicolor/16x16/status/second.png", 0, 255, 0, 255),
         "wrote the replacement icon");
  expect(temporary.writePng("icons-a/hicolor/16x16/status/direct-icon.png", 255, 0, 0, 255),
         "wrote the XDG copy of the direct icon");
  expect(temporary.writePng("icons-a/hicolor/16x16/status/standard-icon.png", 0, 0, 255, 255),
         "wrote the standard fallback icon");
  expect(temporary.writePng("item-theme/direct-icon.png", 255, 0, 255, 255),
         "wrote a direct IconThemePath icon");
  expect(temporary.writePng("item-theme/no-extension", 0, 255, 255, 255),
         "wrote a direct IconThemePath file without an extension");
  expect(temporary.writePng("item-theme/hicolor/24x24/status/layout-icon.png", 255, 255, 0, 255),
         "wrote a hicolor IconThemePath layout icon");
  expect(temporary.writePng("item-theme/32x32/apps/plain-layout.png", 0, 255, 0, 255),
         "wrote a plain size IconThemePath layout icon");
  expect(temporary.writePng("item-theme-a/cache-icon.png", 0, 0, 255, 255),
         "wrote the first cache-invalidation icon");
  expect(temporary.writePng("item-theme-b/cache-icon.png", 255, 0, 0, 255),
         "wrote the second cache-invalidation icon");
  expect(!temporary.path().empty(), "temporary paths are usable");

  const std::vector<std::string> roots = {root_a.string(), root_b.string(), root_c.string()};
  const std::string item_theme = (temporary.path() / "item-theme").string();
  const std::string item_theme_a = (temporary.path() / "item-theme-a").string();
  const std::string item_theme_b = (temporary.path() / "item-theme-b").string();

  {
    const auto path = obar::resolveIconPath(roots, "blueman-tray", 12);
    expect(path.has_value() &&
               path->find("icons-a/hicolor/16x16/status/blueman-tray.png") != std::string::npos,
           "closest hicolor size across roots wins for size 12");
  }
  {
    const auto path = obar::resolveIconPath(roots, "blueman-tray", 24);
    expect(path.has_value() &&
               path->find("icons-b/hicolor/24x24/status/blueman-tray.png") != std::string::npos,
           "an exact hicolor size in another root is preferred");
  }
  {
    const auto path = obar::resolveIconPath(roots, "blueman-tray", 40);
    expect(path.has_value() &&
               path->find("icons-a/hicolor/48x48/status/blueman-tray.png") != std::string::npos,
           "size ties use the larger hicolor PNG");
  }
  {
    const auto path = obar::resolveIconPath(roots, "other", 24);
    expect(path.has_value() &&
               path->find("icons-a/hicolor/16x16/status/other.png") != std::string::npos,
           "hicolor is preferred over a better-sized fallback theme");
  }
  {
    const std::vector<std::string> fallback_roots = {root_c.string()};
    const auto path = obar::resolveIconPath(fallback_roots, "missing", 24);
    expect(!path.has_value(), "missing icon names resolve to nothing");
  }
  {
    const std::vector<std::string> fallback_roots = {root_c.string()};
    const auto path = obar::resolveIconPath(fallback_roots, "other", 24);
    expect(path.has_value() && path->find("Papirus/24x24/status/other.png") != std::string::npos,
           "fallback themes are used when hicolor has no match");
  }
  {
    expect(!obar::resolveIconPath(roots, "../escape", 16).has_value(),
           "path traversal in an icon name is rejected");
    expect(!obar::resolveIconPath(roots, "nested/name", 16).has_value(),
           "path separators in an icon name are rejected");
  }

  {
    const auto path = obar::resolveIconThemePath(item_theme, "direct-icon", 16);
    expect(path.has_value() && path->find("item-theme/direct-icon.png") != std::string::npos,
           "IconThemePath resolves a direct PNG before XDG roots");
  }
  {
    const auto path = obar::resolveIconThemePath(item_theme, "no-extension", 16);
    expect(path.has_value() && path->find("item-theme/no-extension") != std::string::npos,
           "IconThemePath resolves an exact file without a .png suffix");
  }
  {
    const auto path = obar::resolveIconThemePath(item_theme, "layout-icon", 24);
    expect(path.has_value() &&
               path->find("item-theme/hicolor/24x24/status/layout-icon.png") != std::string::npos,
           "IconThemePath searches the hicolor size/context layout");
  }
  {
    const auto path = obar::resolveIconThemePath(item_theme, "plain-layout", 32);
    expect(path.has_value() &&
               path->find("item-theme/32x32/apps/plain-layout.png") != std::string::npos,
           "IconThemePath searches a plain size/context layout");
  }
  {
    expect(!obar::resolveIconThemePath(item_theme, "missing", 16).has_value(),
           "a missing IconThemePath icon resolves to nothing");
    expect(!obar::resolveIconThemePath("relative/icons", "direct-icon", 16).has_value(),
           "a relative IconThemePath is rejected");
    expect(!obar::resolveIconThemePath(item_theme + "/../icons-a", "direct-icon", 16).has_value(),
           "IconThemePath traversal is rejected");
    expect(!obar::resolveIconThemePath(item_theme, "../direct-icon", 16).has_value(),
           "IconThemePath traversal in the icon name is rejected");
  }

  {
    const auto decoded =
        obar::decodePngFile((root_a / "hicolor/16x16/status/blueman-tray.png").string());
    expect(decoded.has_value(), "PNG icon decodes");
    if (decoded) {
      expect(decoded->width == 2 && decoded->height == 2, "decoded PNG keeps its dimensions");
      expect(decoded->rgba.size() == 16, "decoded PNG is straight RGBA8");
      expect(decoded->rgba[0] == 255 && decoded->rgba[1] == 0 && decoded->rgba[2] == 0 &&
                 decoded->rgba[3] == 255,
             "decoded PNG keeps red and alpha");
    }
  }

  {
    obar::TrayIconTheme theme(roots);
    obar::TrayItem item = itemWithIcon("item", 1, "blueman-tray");
    const obar::TrayIcon* first = theme.iconFor(item, 16);
    expect(first != nullptr && first->valid() && first->size == 16,
           "theme icon decodes at size 16");
    expect(first != nullptr && first->rgba[0] == 255 && first->rgba[1] == 0,
           "theme icon uses the preferred 16px red PNG");
    expect(theme.cachedIconCount() == 1, "decoded theme icon is cached");

    const obar::TrayIcon* again = theme.iconFor(item, 16);
    expect(again == first, "cached icon is reused at the same revision and size");

    const obar::TrayIcon* larger = theme.iconFor(item, 24);
    expect(larger != nullptr && larger->size == 24, "icon size change invalidates the cache");

    item.revision = 2;
    item.icon_name = "second";
    const obar::TrayIcon* changed = theme.iconFor(item, 16);
    expect(changed != nullptr && changed->rgba[1] == 255 && changed->rgba[0] == 0,
           "revision change replaces the cached icon");
    expect(theme.cachedIconCount() == 1, "old revision does not accumulate entries");

    obar::TrayItem pixmap_item = item;
    pixmap_item.revision = 3;
    pixmap_item.icon_name = "second";
    obar::TrayPixmap pixmap;
    pixmap.width = 1;
    pixmap.height = 1;
    pixmap.argb32 = {255, 255, 0, 0};
    pixmap_item.pixmaps.push_back(pixmap);
    const obar::TrayIcon* pixmap_icon = theme.iconFor(pixmap_item, 16);
    expect(pixmap_icon != nullptr && pixmap_icon->rgba[0] == 255 && pixmap_icon->rgba[1] == 0 &&
               pixmap_icon->rgba[2] == 0,
           "IconPixmap keeps precedence over IconName");

    obar::TrayItem missing = itemWithIcon("missing", 1, "does-not-exist");
    expect(theme.iconFor(missing, 16) == nullptr, "missing theme icon yields no image");
    expect(theme.cachedIconCount() == 2, "failed theme lookup is cached");

    theme.retain({});
    expect(theme.cachedIconCount() == 0, "retain clears stale cached icons");
  }

  {
    obar::TrayIconTheme theme(roots);
    const obar::TrayItem direct = itemWithIcon("direct", 1, "direct-icon", item_theme);
    const obar::TrayIcon* direct_icon = theme.iconFor(direct, 16);
    expect(direct_icon != nullptr && direct_icon->rgba[0] == 255 && direct_icon->rgba[1] == 0 &&
               direct_icon->rgba[2] == 255,
           "an item IconThemePath PNG wins over the XDG root icon");

    const obar::TrayItem fallback = itemWithIcon("fallback", 1, "standard-icon", item_theme);
    const obar::TrayIcon* fallback_icon = theme.iconFor(fallback, 16);
    expect(fallback_icon != nullptr && fallback_icon->rgba[2] == 255 && fallback_icon->rgba[0] == 0,
           "XDG roots are used when the item IconThemePath has no match");

    obar::TrayItem cached = itemWithIcon("cached", 1, "cache-icon", item_theme_a);
    const obar::TrayIcon* first = theme.iconFor(cached, 16);
    expect(first != nullptr && first->rgba[2] == 255 && first->rgba[0] == 0,
           "the first IconThemePath icon is decoded");

    cached.revision = 2;
    cached.icon_theme_path = item_theme_b;
    const obar::TrayIcon* changed = theme.iconFor(cached, 16);
    expect(changed != nullptr && changed->rgba[0] == 255 && changed->rgba[2] == 0,
           "changing IconThemePath with a new revision invalidates the cache");
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d tray icon theme test(s) failed\n", failures);
    return 1;
  }
  std::printf("tray icon theme tests passed\n");
  return 0;
}
