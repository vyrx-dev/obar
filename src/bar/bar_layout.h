#pragma once

#include <memory>
#include <vector>

#include "config/config.h"
#include "ui/widget.h"

namespace obar {

class NetworkService;
class RectRenderer;
class SwayBackend;
class TextRenderer;

class BarLayout {
public:
  BarLayout(const Config& config, SwayBackend& workspaces, NetworkService& network);

  void measure(TextRenderer& text);
  void draw(TextRenderer& text, RectRenderer* rect, int viewport_width, int viewport_height);

private:
  struct Section {
    std::vector<float> widths;
    float total = 0.0F;
  };

  [[nodiscard]] Section measureSection(const std::vector<std::unique_ptr<Widget>>& widgets,
                                       TextRenderer& text) const;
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
