#pragma once

#include <string>

#include "ui/widget.h"

namespace obar {

class ClockWidget : public Widget {
public:
  explicit ClockWidget(std::string format);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;

private:
  [[nodiscard]] std::string currentText() const;

  std::string format_;
};

} // namespace obar
