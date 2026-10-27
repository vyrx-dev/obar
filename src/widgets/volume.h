#pragma once

#include <string>

#include "ui/widget.h"

namespace obar {

class VolumeService;

class VolumeWidget : public Widget {
public:
  VolumeWidget(VolumeService& service, std::string format, std::string format_muted,
               int scroll_step);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;
  bool handleScroll(float local_x, float y, double delta, TextRenderer& text) override;

private:
  [[nodiscard]] std::string label() const;

  VolumeService& service_;
  std::string format_;
  std::string format_muted_;
  int scroll_step_;
};

} // namespace obar
