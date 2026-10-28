#pragma once

#include <cstdint>
#include <map>
#include <string>
#include <vector>

#include "services/tray/tray_state.h"
#include "ui/widget.h"

namespace obar {

class TrayService;

class TrayWidget : public Widget {
public:
  TrayWidget(TrayService& service, std::uint32_t icon_size, std::uint32_t spacing);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;
  bool handleClick(float local_x, float y, MouseButton button, TextRenderer& text) override;

private:
  struct CachedIcon {
    std::uint64_t revision = 0;
    int size = 0;
    TrayIcon icon;
  };

  [[nodiscard]] float step() const;
  [[nodiscard]] const TrayIcon* iconFor(const TrayItem& item) const;

  TrayService& service_;
  std::uint32_t icon_size_ = 12;
  std::uint32_t spacing_ = 4;
  mutable std::map<std::string, CachedIcon> icon_cache_;
};

} // namespace obar
