#include "bar/bar_layout.h"

#include <string>
#include <vector>

#include "render/rect_renderer.h"
#include "services/compositor/sway_backend.h"
#include "services/network/network_service.h"
#include "text/text_renderer.h"
#include "widgets/network.h"
#include "widgets/workspaces.h"

namespace obar {

namespace {

constexpr float kEdgePadding = 8.0F;

std::unique_ptr<Widget> makeWidget(const WidgetConfig& widget, SwayBackend& workspaces,
                                   NetworkService& network) {
  switch (widget.type) {
  case WidgetType::Workspaces:
    return std::make_unique<WorkspacesWidget>(workspaces, widget.workspace_format);
  case WidgetType::Network:
    return std::make_unique<NetworkWidget>(
        network,
        NetworkFormats{widget.format_wifi, widget.format_ethernet, widget.format_disconnected});
  }
  return nullptr;
}

std::vector<std::unique_ptr<Widget>> buildSection(const std::vector<std::string>& names,
                                                  const Config& config, SwayBackend& workspaces,
                                                  NetworkService& network) {
  std::vector<std::unique_ptr<Widget>> widgets;
  widgets.reserve(names.size());
  for (const std::string& name : names) {
    const auto iterator = config.widgets.find(name);
    if (iterator == config.widgets.end()) {
      continue;
    }
    if (std::unique_ptr<Widget> widget = makeWidget(iterator->second, workspaces, network)) {
      widgets.push_back(std::move(widget));
    }
  }
  return widgets;
}

} // namespace

BarLayout::BarLayout(const Config& config, SwayBackend& workspaces, NetworkService& network)
    : config_(config), left_(buildSection(config.bar.modules_left, config, workspaces, network)),
      center_(buildSection(config.bar.modules_center, config, workspaces, network)),
      right_(buildSection(config.bar.modules_right, config, workspaces, network)) {}

BarLayout::Section BarLayout::measureSection(const std::vector<std::unique_ptr<Widget>>& widgets,
                                             TextRenderer& text) const {
  Section section;
  section.widths.reserve(widgets.size());
  for (std::size_t index = 0; index < widgets.size(); ++index) {
    const float width = widgets[index]->measure(text);
    section.widths.push_back(width);
    section.total += width;
    if (index > 0) {
      section.total += static_cast<float>(config_.bar.spacing);
    }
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
  for (std::size_t index = 0; index < widgets.size(); ++index) {
    const float width = section.widths[index];
    const WidgetContext context{
        std::string(),
        WidgetRect{x, 0.0F, width, static_cast<float>(viewport_height)},
        config_.bar,
        viewport_width,
        viewport_height,
        text,
        rect,
    };
    widgets[index]->draw(context, x);
    x += width + static_cast<float>(config_.bar.spacing);
  }
}

void BarLayout::draw(TextRenderer& text, RectRenderer* rect, int viewport_width,
                     int viewport_height) {
  if (viewport_width <= 0 || viewport_height <= 0) {
    return;
  }

  measure(text);

  const float left_x = kEdgePadding;
  drawSection(left_, left_metrics_, left_x, text, rect, viewport_width, viewport_height);

  const float right_x = static_cast<float>(viewport_width) - kEdgePadding - right_metrics_.total;
  drawSection(right_, right_metrics_, right_x, text, rect, viewport_width, viewport_height);

  if (!center_.empty()) {
    const float center_x = (static_cast<float>(viewport_width) - center_metrics_.total) * 0.5F;
    const bool overlaps_left = center_x < left_x + left_metrics_.total;
    const bool overlaps_right = center_x + center_metrics_.total > right_x;
    if (!overlaps_left && !overlaps_right) {
      drawSection(center_, center_metrics_, center_x, text, rect, viewport_width, viewport_height);
    }
  }
}

} // namespace obar
