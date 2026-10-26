#pragma once

#include <string>

#include "ui/widget.h"

namespace obar {

class SwayBackend;

class WorkspacesWidget : public Widget {
public:
  WorkspacesWidget(SwayBackend& backend, std::string format);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;

private:
  SwayBackend& backend_;
  std::string format_;
};

} // namespace obar
