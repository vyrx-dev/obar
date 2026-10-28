#pragma once

#include <cstddef>
#include <string>

#include "services/mpris/mpris_state.h"
#include "ui/widget.h"

namespace obar {

class MprisService;

class MediaWidget : public Widget {
public:
  MediaWidget(MprisService& service, MediaFormats formats, std::size_t max_length);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;

private:
  [[nodiscard]] std::string label() const;

  MprisService& service_;
  MediaFormats formats_;
  std::size_t max_length_;
};

} // namespace obar
