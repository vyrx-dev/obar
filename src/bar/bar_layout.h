#pragma once

#include <memory>
#include <vector>

#include "config/config.h"
#include "ui/widget.h"

namespace obar {

class BatteryService;
class NetworkService;
class RectRenderer;
class SystemMonitorService;
class TextRenderer;
class VolumeService;
class WorkspaceBackend;

class BarLayout {
public:
  BarLayout(const Config& config, WorkspaceBackend& workspaces, NetworkService& network,
            BatteryService& battery, SystemMonitorService& system, VolumeService& volume);

  void measure(TextRenderer& text);
  void draw(TextRenderer& text, RectRenderer* rect, int viewport_width, int viewport_height);
  bool dispatchClick(float x, float y, MouseButton button, TextRenderer& text, int viewport_width);
  bool dispatchScroll(float x, float y, double delta, TextRenderer& text, int viewport_width);

private:
  struct Section {
    std::vector<float> widths;
    float total = 0.0F;
  };

  struct Geometry {
    float left_x = 0.0F;
    float right_x = 0.0F;
    float center_x = 0.0F;
    bool draw_left = false;
    bool draw_right = false;
    bool draw_center = false;
  };

  [[nodiscard]] Section measureSection(const std::vector<std::unique_ptr<Widget>>& widgets,
                                       TextRenderer& text) const;
  [[nodiscard]] Geometry computeGeometry(int viewport_width);
  [[nodiscard]] Widget* hitTestSection(const std::vector<std::unique_ptr<Widget>>& widgets,
                                       const Section& section, float start_x, float x,
                                       float& local_x) const;
  void drawSection(const std::vector<std::unique_ptr<Widget>>& widgets, const Section& section,
                   float start_x, TextRenderer& text, RectRenderer* rect, int viewport_width,
                   int viewport_height) const;

  const Config& config_;
  std::vector<std::unique_ptr<Widget>> left_;
  std::vector<std::unique_ptr<Widget>> center_;
  std::vector<std::unique_ptr<Widget>> right_;
  Section left_metrics_;
  Section center_metrics_;
  Section right_metrics_;
  bool left_overlap_warned_ = false;
};

} // namespace obar
