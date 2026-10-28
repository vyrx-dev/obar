#include "bar/bar_layout.h"

#include <cstdio>
#include <string>
#include <vector>

#include "render/image_renderer.h"
#include "render/rect_renderer.h"
#include "services/audio/volume_service.h"
#include "services/battery/battery_service.h"
#include "services/compositor/workspace_backend.h"
#include "services/mpris/mpris_service.h"
#include "services/network/network_service.h"
#include "services/system/system_monitor_service.h"
#include "services/tray/tray_service.h"
#include "text/text_renderer.h"
#include "widgets/battery.h"
#include "widgets/clock.h"
#include "widgets/media.h"
#include "widgets/network.h"
#include "widgets/system.h"
#include "widgets/tray.h"
#include "widgets/volume.h"
#include "widgets/workspaces.h"

namespace obar {

namespace {

std::unique_ptr<Widget> makeWidget(const WidgetConfig& widget, WorkspaceBackend& workspaces,
                                   NetworkService& network, BatteryService& battery,
                                   SystemMonitorService& system, VolumeService& volume,
                                   MprisService& media, TrayService& tray,
                                   std::string_view output_name) {
  switch (widget.type) {
  case WidgetType::Workspaces:
    return std::make_unique<WorkspacesWidget>(
        workspaces, widget.workspace_format, std::string(output_name), widget.show_all_outputs,
        widget.workspace_scroll_up, widget.workspace_scroll_down);
  case WidgetType::Network:
    return std::make_unique<NetworkWidget>(
        network,
        NetworkFormats{widget.format_wifi, widget.format_ethernet, widget.format_disconnected});
  case WidgetType::Clock:
    return std::make_unique<ClockWidget>(widget.clock_format);
  case WidgetType::Cpu:
    return std::make_unique<CpuWidget>(system, widget.cpu_format, widget.cpu_critical_threshold);
  case WidgetType::Temperature:
    return std::make_unique<TemperatureWidget>(system, widget.temperature_format,
                                               widget.temperature_critical_threshold);
  case WidgetType::Memory:
    return std::make_unique<MemoryWidget>(system, widget.memory_format);
  case WidgetType::Disk:
    return std::make_unique<DiskWidget>(system, widget.disk_format, widget.disk_path);
  case WidgetType::Volume:
    return std::make_unique<VolumeWidget>(volume, widget.volume_format, widget.volume_format_muted,
                                          widget.volume_scroll_step);
  case WidgetType::Battery:
    return std::make_unique<BatteryWidget>(
        battery,
        BatteryFormats{widget.battery_format, widget.battery_format_charging,
                       widget.battery_format_discharging, widget.battery_format_plugged},
        widget.battery_warning_threshold, widget.battery_critical_threshold);
  case WidgetType::Media:
    return std::make_unique<MediaWidget>(
        media,
        MediaFormats{widget.media_format, widget.media_format_paused, widget.media_format_stopped},
        widget.media_max_length);
  case WidgetType::Tray:
    return std::make_unique<TrayWidget>(tray, widget.tray_icon_size, widget.tray_spacing);
  }
  return nullptr;
}

} // namespace

BarLayout::Section BarLayout::buildSection(const std::vector<std::string>& names,
                                           const Config& config, WorkspaceBackend& workspaces,
                                           NetworkService& network, BatteryService& battery,
                                           SystemMonitorService& system, VolumeService& volume,
                                           MprisService& media, TrayService& tray,
                                           std::string_view output_name) {
  Section section;
  section.items.reserve(names.size());
  for (const std::string& name : names) {
    const auto iterator = config.widgets.find(name);
    if (iterator == config.widgets.end()) {
      continue;
    }
    if (std::unique_ptr<Widget> widget = makeWidget(iterator->second, workspaces, network, battery,
                                                    system, volume, media, tray, output_name)) {
      section.items.push_back(Item{std::move(widget), iterator->second.padding_left,
                                   iterator->second.padding_right, iterator->second.margin_right});
    }
  }
  return section;
}

BarLayout::BarLayout(const Config& config, WorkspaceBackend& workspaces, NetworkService& network,
                     BatteryService& battery, SystemMonitorService& system, VolumeService& volume,
                     MprisService& media, TrayService& tray, std::string output_name)
    : config_(config), left_(buildSection(config.bar.modules_left, config, workspaces, network,
                                          battery, system, volume, media, tray, output_name)),
      center_(buildSection(config.bar.modules_center, config, workspaces, network, battery, system,
                           volume, media, tray, output_name)),
      right_(buildSection(config.bar.modules_right, config, workspaces, network, battery, system,
                          volume, media, tray, output_name)) {}

void BarLayout::measureSection(Section& section, TextRenderer& text) const {
  section.total = 0.0F;
  bool has_visible = false;
  for (Item& item : section.items) {
    item.text_width = item.widget->measure(text);
    if (!item.visible()) {
      continue;
    }
    if (has_visible) {
      section.total += static_cast<float>(config_.bar.spacing);
    }
    section.total += item.outerWidth() + static_cast<float>(item.margin_right);
    has_visible = true;
  }
}

void BarLayout::measure(TextRenderer& text) {
  measureSection(left_, text);
  measureSection(center_, text);
  measureSection(right_, text);
}

void BarLayout::drawSection(const Section& section, float start_x, TextRenderer& text,
                            RectRenderer* rect, ImageRenderer* image, int viewport_width,
                            int viewport_height) const {
  float x = start_x;
  bool has_visible = false;
  for (const Item& item : section.items) {
    if (!item.visible()) {
      continue;
    }
    if (has_visible) {
      x += static_cast<float>(config_.bar.spacing);
    }
    const float outer_width = item.outerWidth();
    const WidgetContext context{
        WidgetRect{x, 0.0F, outer_width, static_cast<float>(viewport_height)},
        config_.bar,
        viewport_width,
        viewport_height,
        text,
        rect,
        image,
    };
    item.widget->draw(context, x + static_cast<float>(item.padding_left));
    x += outer_width + static_cast<float>(item.margin_right);
    has_visible = true;
  }
}

BarLayout::Geometry BarLayout::computeGeometry(int viewport_width) {
  Geometry geometry;
  const float edge_padding = static_cast<float>(config_.bar.edge_padding);
  geometry.left_x = edge_padding;
  geometry.right_x = static_cast<float>(viewport_width) - edge_padding - right_.total;
  const bool left_visible = !left_.items.empty() && left_.total > 0.0F;
  const bool right_visible = !right_.items.empty() && right_.total > 0.0F;

  geometry.draw_left = left_visible;
  if (left_visible && right_visible &&
      geometry.left_x + left_.total + static_cast<float>(config_.bar.spacing) > geometry.right_x) {
    geometry.draw_left = false;
    if (!left_overlap_warned_) {
      std::fprintf(stderr,
                   "obar: [bar/layout] left and right sections overlap; hiding the left section\n");
      left_overlap_warned_ = true;
    }
  }
  geometry.draw_right = right_visible;

  if (!center_.items.empty()) {
    geometry.center_x = (static_cast<float>(viewport_width) - center_.total) * 0.5F;
    const bool overlaps_left = geometry.center_x < geometry.left_x + left_.total;
    const bool overlaps_right = geometry.center_x + center_.total > geometry.right_x;
    geometry.draw_center = !overlaps_left && !overlaps_right;
  }
  return geometry;
}

void BarLayout::draw(TextRenderer& text, RectRenderer* rect, ImageRenderer* image,
                     int viewport_width, int viewport_height) {
  if (viewport_width <= 0 || viewport_height <= 0) {
    return;
  }

  measure(text);
  const Geometry geometry = computeGeometry(viewport_width);

  if (geometry.draw_left) {
    drawSection(left_, geometry.left_x, text, rect, image, viewport_width, viewport_height);
  }
  if (geometry.draw_right) {
    drawSection(right_, geometry.right_x, text, rect, image, viewport_width, viewport_height);
  }
  if (geometry.draw_center) {
    drawSection(center_, geometry.center_x, text, rect, image, viewport_width, viewport_height);
  }
}

Widget* BarLayout::hitTestSection(const Section& section, float start_x, float x,
                                  float& local_x) const {
  float cursor = start_x;
  bool has_visible = false;
  for (const Item& item : section.items) {
    if (!item.visible()) {
      continue;
    }
    if (has_visible) {
      cursor += static_cast<float>(config_.bar.spacing);
    }
    const float outer_width = item.outerWidth();
    if (x >= cursor && x < cursor + outer_width) {
      local_x = x - cursor - static_cast<float>(item.padding_left);
      return item.widget.get();
    }
    cursor += outer_width + static_cast<float>(item.margin_right);
    has_visible = true;
  }
  return nullptr;
}

bool BarLayout::dispatchClick(float x, float y, MouseButton button, TextRenderer& text,
                              int viewport_width) {
  if (viewport_width <= 0) {
    return false;
  }
  measure(text);
  const Geometry geometry = computeGeometry(viewport_width);
  float local_x = 0.0F;

  if (geometry.draw_center) {
    if (Widget* widget = hitTestSection(center_, geometry.center_x, x, local_x)) {
      return widget->handleClick(local_x, y, button, text);
    }
  }
  if (geometry.draw_right) {
    if (Widget* widget = hitTestSection(right_, geometry.right_x, x, local_x)) {
      return widget->handleClick(local_x, y, button, text);
    }
  }
  if (geometry.draw_left) {
    if (Widget* widget = hitTestSection(left_, geometry.left_x, x, local_x)) {
      return widget->handleClick(local_x, y, button, text);
    }
  }
  return false;
}

bool BarLayout::dispatchScroll(float x, float y, double delta, TextRenderer& text,
                               int viewport_width) {
  if (viewport_width <= 0) {
    return false;
  }
  measure(text);
  const Geometry geometry = computeGeometry(viewport_width);
  float local_x = 0.0F;

  if (geometry.draw_center) {
    if (Widget* widget = hitTestSection(center_, geometry.center_x, x, local_x)) {
      return widget->handleScroll(local_x, y, delta, text);
    }
  }
  if (geometry.draw_right) {
    if (Widget* widget = hitTestSection(right_, geometry.right_x, x, local_x)) {
      return widget->handleScroll(local_x, y, delta, text);
    }
  }
  if (geometry.draw_left) {
    if (Widget* widget = hitTestSection(left_, geometry.left_x, x, local_x)) {
      return widget->handleScroll(local_x, y, delta, text);
    }
  }
  return false;
}

} // namespace obar
