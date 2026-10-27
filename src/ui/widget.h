#pragma once

#include "config/config.h"
#include "input/input.h"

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
  virtual bool handleClick(float local_x, float y, MouseButton button, TextRenderer& text) {
    (void)local_x;
    (void)y;
    (void)button;
    (void)text;
    return false;
  }
  virtual bool handleScroll(float local_x, float y, double delta, TextRenderer& text) {
    (void)local_x;
    (void)y;
    (void)delta;
    (void)text;
    return false;
  }
  [[nodiscard]] virtual bool animationActive() const {
    return false;
  }
  virtual bool tickAnimation() {
    return false;
  }
};

} // namespace obar
