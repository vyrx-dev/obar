#pragma once

#include <string>

#include "config/config.h"

namespace obar {

class RectRenderer;
class TextRenderer;

struct WidgetRect {
  float x = 0.0F;
  float y = 0.0F;
  float width = 0.0F;
  float height = 0.0F;
};

struct WidgetContext {
  std::string text;
  WidgetRect rect;
  const BarConfig& config;
  int viewport_width = 0;
  int viewport_height = 0;
  TextRenderer& text_renderer;
  RectRenderer* rect_renderer = nullptr;
};

class Widget {
public:
  virtual ~Widget() = default;

  [[nodiscard]] virtual float measure(TextRenderer& text) const = 0;
  virtual void draw(const WidgetContext& context, float x) const = 0;
};

} // namespace obar
