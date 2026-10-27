#include "bar/bar_layout.h"

#include <cstdio>
#include <string>
#include <vector>

#include "render/rect_renderer.h"
#include "services/audio/volume_service.h"
#include "services/battery/battery_service.h"
#include "services/compositor/workspace_backend.h"
#include "services/network/network_service.h"
#include "services/system/system_monitor_service.h"
#include "text/text_renderer.h"
#include "widgets/battery.h"
#include "widgets/clock.h"
#include "widgets/network.h"
#include "widgets/system.h"
#include "widgets/volume.h"
#include "widgets/workspaces.h"

namespace obar {

namespace {

constexpr float kEdgePadding = 8.0F;

std::unique_ptr<Widget> makeWidget(const WidgetConfig& widget, WorkspaceBackend& workspaces,
                                   NetworkService& network, BatteryService& battery,
                                   SystemMonitorService& system, VolumeService& volume) {
  switch (widget.type) {
  case WidgetType::Workspaces:
    return std::make_unique<WorkspacesWidget>(workspaces, widget.workspace_format,
                                              widget.show_all_outputs, widget.workspace_scroll_up,
                                              widget.workspace_scroll_down);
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
  }
  return nullptr;
}

std::vector<std::unique_ptr<Widget>>
buildSection(const std::vector<std::string>& names, const Config& config,
             WorkspaceBackend& workspaces, NetworkService& network, BatteryService& battery,
             SystemMonitorService& system, VolumeService& volume) {
  std::vector<std::unique_ptr<Widget>> widgets;
  widgets.reserve(names.size());
  for (const std::string& name : names) {
    const auto iterator = config.widgets.find(name);
    if (iterator == config.widgets.end()) {
      continue;
    }
    if (std::unique_ptr<Widget> widget =
            makeWidget(iterator->second, workspaces, network, battery, system, volume)) {
      widgets.push_back(std::move(widget));
    }
  }
  return widgets;
}

} // namespace

BarLayout::BarLayout(const Config& config, WorkspaceBackend& workspaces, NetworkService& network,
                     BatteryService& battery, SystemMonitorService& system, VolumeService& volume)
    : config_(config), left_(buildSection(config.bar.modules_left, config, workspaces, network,
                                          battery, system, volume)),
      center_(buildSection(config.bar.modules_center, config, workspaces, network, battery, system,
                           volume)),
      right_(buildSection(config.bar.modules_right, config, workspaces, network, battery, system,
                          volume)) {}

BarLayout::Section BarLayout::measureSection(const std::vector<std::unique_ptr<Widget>>& widgets,
                                             TextRenderer& text) const {
  Section section;
  section.widths.reserve(widgets.size());
  bool has_nonzero = false;
  for (const std::unique_ptr<Widget>& widget : widgets) {
    const float width = widget->measure(text);
    section.widths.push_back(width);
    if (width <= 0.0F) {
      continue;
    }
    if (has_nonzero) {
      section.total += static_cast<float>(config_.bar.spacing);
    }
    section.total += width;
    has_nonzero = true;
  }
  return section;
}

void BarLayout::measure(TextRenderer& text) {
  left_metrics_ = measureSection(left_, text);
  center_metrics_ = measureSection(center_, text);
  right_metrics_ = measureSection(right_, text);
}

void BarLayout::drawSection(const std::vector<std::unique_ptr<Widget>>& widgets,
                            const Section& section, float start_x, TextRenderer& text,
                            RectRenderer* rect, int viewport_width, int viewport_height) const {
  float x = start_x;
  bool has_nonzero = false;
  for (std::size_t index = 0; index < widgets.size(); ++index) {
    const float width = section.widths[index];
    if (width <= 0.0F) {
      continue;
    }
    if (has_nonzero) {
      x += static_cast<float>(config_.bar.spacing);
    }
    const WidgetContext context{
        WidgetRect{x, 0.0F, width, static_cast<float>(viewport_height)},
        config_.bar,
        viewport_width,
        viewport_height,
        text,
        rect,
    };
    widgets[index]->draw(context, x);
    x += width;
    has_nonzero = true;
  }
}

BarLayout::Geometry BarLayout::computeGeometry(int viewport_width) {
  Geometry geometry;
  geometry.left_x = kEdgePadding;
  geometry.right_x = static_cast<float>(viewport_width) - kEdgePadding - right_metrics_.total;
  const bool left_visible = !left_.empty() && left_metrics_.total > 0.0F;
  const bool right_visible = !right_.empty() && right_metrics_.total > 0.0F;

  geometry.draw_left = left_visible;
  if (left_visible && right_visible &&
      geometry.left_x + left_metrics_.total + static_cast<float>(config_.bar.spacing) >
          geometry.right_x) {
    geometry.draw_left = false;
    if (!left_overlap_warned_) {
      std::fprintf(stderr,
                   "obar: [bar/layout] left and right sections overlap; hiding the left section\n");
      left_overlap_warned_ = true;
    }
  }
  geometry.draw_right = right_visible;

  if (!center_.empty()) {
    geometry.center_x = (static_cast<float>(viewport_width) - center_metrics_.total) * 0.5F;
    const bool overlaps_left = geometry.center_x < geometry.left_x + left_metrics_.total;
    const bool overlaps_right = geometry.center_x + center_metrics_.total > geometry.right_x;
    geometry.draw_center = !overlaps_left && !overlaps_right;
  }
  return geometry;
}

void BarLayout::draw(TextRenderer& text, RectRenderer* rect, int viewport_width,
                     int viewport_height) {
  if (viewport_width <= 0 || viewport_height <= 0) {
    return;
  }

  measure(text);
  const Geometry geometry = computeGeometry(viewport_width);

  if (geometry.draw_left) {
    drawSection(left_, left_metrics_, geometry.left_x, text, rect, viewport_width, viewport_height);
  }
  if (geometry.draw_right) {
    drawSection(right_, right_metrics_, geometry.right_x, text, rect, viewport_width,
                viewport_height);
  }
  if (geometry.draw_center) {
    drawSection(center_, center_metrics_, geometry.center_x, text, rect, viewport_width,
                viewport_height);
  }
}

Widget* BarLayout::hitTestSection(const std::vector<std::unique_ptr<Widget>>& widgets,
                                  const Section& section, float start_x, float x,
                                  float& local_x) const {
  float cursor = start_x;
  bool has_nonzero = false;
  for (std::size_t index = 0; index < widgets.size(); ++index) {
    const float width = section.widths[index];
    if (width <= 0.0F) {
      continue;
    }
    if (has_nonzero) {
      cursor += static_cast<float>(config_.bar.spacing);
    }
    if (x >= cursor && x < cursor + width) {
      local_x = x - cursor;
      return widgets[index].get();
    }
    cursor += width;
    has_nonzero = true;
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
    if (Widget* widget = hitTestSection(center_, center_metrics_, geometry.center_x, x, local_x)) {
      return widget->handleClick(local_x, y, button, text);
    }
  }
  if (geometry.draw_right) {
    if (Widget* widget = hitTestSection(right_, right_metrics_, geometry.right_x, x, local_x)) {
      return widget->handleClick(local_x, y, button, text);
    }
  }
  if (geometry.draw_left) {
    if (Widget* widget = hitTestSection(left_, left_metrics_, geometry.left_x, x, local_x)) {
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
    if (Widget* widget = hitTestSection(center_, center_metrics_, geometry.center_x, x, local_x)) {
      return widget->handleScroll(local_x, y, delta, text);
    }
  }
  if (geometry.draw_right) {
    if (Widget* widget = hitTestSection(right_, right_metrics_, geometry.right_x, x, local_x)) {
      return widget->handleScroll(local_x, y, delta, text);
    }
  }
  if (geometry.draw_left) {
    if (Widget* widget = hitTestSection(left_, left_metrics_, geometry.left_x, x, local_x)) {
      return widget->handleScroll(local_x, y, delta, text);
    }
  }
  return false;
}

} // namespace obar
