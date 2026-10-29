#include <cstdint>
#include <cstdio>
#include <optional>
#include <utility>
#include <vector>

#include "services/tray/tray_state.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

obar::TrayPixmap pixmap(int width, int height, std::vector<std::uint8_t> argb) {
  obar::TrayPixmap value;
  value.width = width;
  value.height = height;
  value.argb32 = std::move(argb);
  return value;
}

} // namespace

int main() {
  {
    const obar::TrayPixmap source = pixmap(1, 1, {0x11, 0x22, 0x33, 0x44});
    const std::vector<std::uint8_t> rgba = obar::argb32ToRgba(source);
    expect(rgba.size() == 4, "ARGB conversion keeps four channels");
    expect(rgba.size() == 4 && rgba[0] == 0x22 && rgba[1] == 0x33 && rgba[2] == 0x44 &&
               rgba[3] == 0x11,
           "ARGB network order converts to RGBA");
  }

  {
    const obar::TrayPixmap invalid = pixmap(2, 2, {1, 2, 3});
    expect(!invalid.usable(), "short pixmap payload is unusable");
    expect(obar::argb32ToRgba(invalid).empty(), "short pixmap converts to nothing");
  }

  {
    const obar::TrayPixmap zero = pixmap(0, 4, {});
    const obar::TrayPixmap short_data = pixmap(2, 2, {0, 0, 0});
    const obar::TrayPixmap small = pixmap(1, 1, {0, 0, 0, 0});
    const obar::TrayPixmap medium = pixmap(2, 2, std::vector<std::uint8_t>(16, 0));
    const obar::TrayPixmap large = pixmap(4, 3, std::vector<std::uint8_t>(48, 0));
    const std::vector<obar::TrayPixmap> pixmaps = {zero, short_data, small, medium, large};
    const obar::TrayPixmap* selected = obar::chooseTrayPixmap(pixmaps);
    expect(selected == &pixmaps.back(), "largest usable pixmap is selected");
  }

  {
    const std::vector<obar::TrayPixmap> empty;
    expect(obar::chooseTrayPixmap(empty) == nullptr, "empty pixmap list selects nothing");
  }

  {
    const obar::TrayPixmap source = pixmap(2, 1, {255, 255, 0, 0, 255, 0, 255, 0});
    const std::optional<obar::TrayIcon> icon = obar::prepareTrayIcon(source, 2);
    expect(icon.has_value(), "2x1 pixmap scales to 2x2");
    if (icon) {
      expect(icon->size == 2 && icon->rgba.size() == 16, "scaled icon has a transparent square");
      expect(icon->rgba[0] == 255 && icon->rgba[1] == 0 && icon->rgba[2] == 0 &&
                 icon->rgba[3] == 255,
             "first scaled pixel keeps red");
      expect(icon->rgba[4] == 0 && icon->rgba[5] == 255 && icon->rgba[6] == 0 &&
                 icon->rgba[7] == 255,
             "second scaled pixel keeps green");
      expect(icon->rgba[8] == 0 && icon->rgba[9] == 0 && icon->rgba[10] == 0 && icon->rgba[11] == 0,
             "padding row is transparent");
    }
  }

  {
    const obar::TrayPixmap source = pixmap(1, 2, {255, 10, 20, 30, 255, 40, 50, 60});
    const std::optional<obar::TrayIcon> icon = obar::prepareTrayIcon(source, 4);
    expect(icon.has_value(), "1x2 pixmap scales to 4x4");
    if (icon) {
      expect(icon->rgba[0] == 0 && icon->rgba[1] == 0 && icon->rgba[2] == 0 && icon->rgba[3] == 0,
             "left padding column is transparent");
      const std::size_t first = (0U * 4U + 1U) * 4U;
      expect(icon->rgba[first] == 10 && icon->rgba[first + 1] == 20 &&
                 icon->rgba[first + 2] == 30 && icon->rgba[first + 3] == 255,
             "top icon pixel uses the first source row");
      const std::size_t second = (2U * 4U + 1U) * 4U;
      expect(icon->rgba[second] == 40 && icon->rgba[second + 1] == 50 &&
                 icon->rgba[second + 2] == 60 && icon->rgba[second + 3] == 255,
             "lower icon pixel uses the second source row");
    }
  }

  {
    const obar::TrayPixmap source = pixmap(1, 1, {0, 0, 0, 0});
    expect(!obar::prepareTrayIcon(source, 0).has_value(), "zero target size is rejected");
    expect(!obar::prepareTrayIcon(source, -4).has_value(), "negative target size is rejected");
    const obar::TrayPixmap invalid = pixmap(4, 4, {0, 0, 0, 0});
    expect(!obar::prepareTrayIcon(invalid, 8).has_value(), "unusable source pixmap is rejected");
  }

  {
    obar::TrayItem item;
    item.status = "Active";
    expect(obar::isTrayItemVisible(item), "Active item is visible");
    item.status = "NeedsAttention";
    expect(obar::isTrayItemVisible(item), "NeedsAttention item is visible");
    item.status = "Passive";
    expect(!obar::isTrayItemVisible(item), "Passive item is hidden");
    item.status = "";
    expect(obar::isTrayItemVisible(item), "empty status is kept visible");
    item.status = "UnknownFutureValue";
    expect(obar::isTrayItemVisible(item), "unknown status is kept visible");
  }

  {
    const obar::TrayItem left;
    obar::TrayItem right = left;
    right.key = "key";
    right.revision = 1;
    right.pixmaps.push_back(pixmap(1, 1, {0, 0, 0, 0}));
    obar::TrayItem changed = right;
    changed.revision = 9;
    expect(obar::trayItemContentEqual(right, changed), "content comparison ignores revision");
    changed.title = "changed";
    expect(!obar::trayItemContentEqual(right, changed), "content comparison sees title changes");
    changed = right;
    changed.icon_theme_path = "/tmp/theme";
    expect(!obar::trayItemContentEqual(right, changed),
           "content comparison sees IconThemePath changes");
  }

  {
    const std::vector<std::uint8_t> rgba = {255, 0, 0, 255, 0, 255, 0, 255};
    const std::optional<obar::TrayIcon> icon = obar::prepareRgbaIcon(rgba, 2, 1, 2);
    expect(icon.has_value(), "straight RGBA image scales to a square icon");
    if (icon) {
      expect(icon->valid(), "scaled RGBA icon is valid");
      expect(icon->rgba[0] == 255 && icon->rgba[1] == 0 && icon->rgba[2] == 0 &&
                 icon->rgba[3] == 255,
             "RGBA scaling keeps the first pixel");
      expect(icon->rgba[4] == 0 && icon->rgba[5] == 255 && icon->rgba[6] == 0 &&
                 icon->rgba[7] == 255,
             "RGBA scaling keeps the second pixel");
    }
    expect(!obar::prepareRgbaIcon({1, 2, 3}, 2, 2, 4).has_value(),
           "short RGBA payload is rejected");
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d tray icon test(s) failed\n", failures);
    return 1;
  }
  std::printf("tray icon tests passed\n");
  return 0;
}
