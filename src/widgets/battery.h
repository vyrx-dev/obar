#pragma once

#include <string>

#include "services/battery/battery_state.h"
#include "ui/widget.h"

namespace obar {

class BatteryService;

class BatteryWidget : public Widget {
public:
  BatteryWidget(BatteryService& service, BatteryFormats formats, int warning_threshold,
                int critical_threshold);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;

private:
  [[nodiscard]] std::string label() const;

  BatteryService& service_;
  BatteryFormats formats_;
  int warning_threshold_;
  int critical_threshold_;
};

} // namespace obar
