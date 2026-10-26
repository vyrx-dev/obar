#pragma once

#include "services/network/network_state.h"
#include "ui/widget.h"

namespace obar {

class NetworkService;

class NetworkWidget : public Widget {
public:
  NetworkWidget(NetworkService& service, NetworkFormats formats);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;

private:
  NetworkService& service_;
  NetworkFormats formats_;
};

} // namespace obar
