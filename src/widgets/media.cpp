#include "widgets/media.h"

#include <cstdint>
#include <string>
#include <utility>

#include "services/mpris/mpris_service.h"
#include "text/text_renderer.h"

namespace obar {

namespace {

constexpr std::uint8_t kPausedAlphaPercent = 40;

Color pausedColor(Color color) {
  color.a = static_cast<std::uint8_t>((static_cast<unsigned>(color.a) * kPausedAlphaPercent + 50U) /
                                      100U);
  return color;
}

} // namespace

MediaWidget::MediaWidget(MprisService& service, MediaFormats formats, std::size_t max_length)
    : service_(service), formats_(std::move(formats)), max_length_(max_length) {}

std::string MediaWidget::label() const {
  return formatMediaText(service_.snapshot(), formats_, max_length_);
}

float MediaWidget::measure(TextRenderer& text) const {
  return text.measure(label());
}

void MediaWidget::draw(const WidgetContext& context, float x) const {
  if (context.viewport_width <= 0 || context.viewport_height <= 0) {
    return;
  }

  const std::string text = label();
  if (text.empty()) {
    return;
  }

  Color color = context.config.foreground;
  if (service_.snapshot().status == PlaybackStatus::Paused) {
    color = pausedColor(color);
  }

  const float baseline =
      context.text_renderer.verticallyCenteredBaseline(static_cast<float>(context.viewport_height));
  context.text_renderer.draw(text, x, baseline, color, context.viewport_width,
                             context.viewport_height);
}

} // namespace obar
