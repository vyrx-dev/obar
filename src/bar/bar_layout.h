#pragma once

#include <memory>
#include <string>
#include <string_view>
#include <vector>

#include "config/config.h"
#include "ui/widget.h"

namespace obar {

class BatteryService;
class ImageRenderer;
class MprisService;
class NetworkService;
class RectRenderer;
class SystemMonitorService;
class TextRenderer;
class TrayService;
class VolumeService;
class WorkspaceBackend;

class BarLayout {
public:
  BarLayout(const Config& config, WorkspaceBackend& workspaces, NetworkService& network,
            BatteryService& battery, SystemMonitorService& system, VolumeService& volume,
            MprisService& media, TrayService& tray, std::string output_name);

  void measure(TextRenderer& text);
  void draw(TextRenderer& text, RectRenderer* rect, ImageRenderer* image, int viewport_width,
            int viewport_height);
  bool dispatchClick(float x, float y, MouseButton button, TextRenderer& text, int viewport_width);
  bool dispatchScroll(float x, float y, double delta, TextRenderer& text, int viewport_width);

private:
  struct Item {
    std::unique_ptr<Widget> widget;
    std::uint32_t padding_left = 0;
    std::uint32_t padding_right = 0;
    std::uint32_t margin_right = 0;
    float text_width = 0.0F;

    [[nodiscard]] bool visible() const {
      return text_width > 0.0F;
    }

    [[nodiscard]] float outerWidth() const {
      return text_width + static_cast<float>(padding_left) + static_cast<float>(padding_right);
    }
  };

  struct Section {
    std::vector<Item> items;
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

  [[nodiscard]] static Section buildSection(const std::vector<std::string>& names,
                                            const Config& config, WorkspaceBackend& workspaces,
                                            NetworkService& network, BatteryService& battery,
                                            SystemMonitorService& system, VolumeService& volume,
                                            MprisService& media, TrayService& tray,
                                            std::string_view output_name);
  void measureSection(Section& section, TextRenderer& text) const;
  [[nodiscard]] Geometry computeGeometry(int viewport_width);
  [[nodiscard]] Widget* hitTestSection(const Section& section, float start_x, float x,
                                       float& local_x) const;
  void drawSection(const Section& section, float start_x, TextRenderer& text, RectRenderer* rect,
                   ImageRenderer* image, int viewport_width, int viewport_height) const;

  const Config& config_;
  Section left_;
  Section center_;
  Section right_;
  bool left_overlap_warned_ = false;
};

} // namespace obar
