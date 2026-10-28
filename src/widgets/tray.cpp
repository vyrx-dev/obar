#include "widgets/tray.h"

#include <algorithm>
#include <cstddef>
#include <utility>

#include "render/image_renderer.h"
#include "render/rect_renderer.h"
#include "services/tray/tray_service.h"
#include "text/text_renderer.h"

namespace obar {

TrayWidget::TrayWidget(TrayService& service, std::uint32_t icon_size, std::uint32_t spacing)
    : service_(service), icon_size_(icon_size == 0 ? 12 : icon_size), spacing_(spacing) {}

float TrayWidget::step() const {
  return static_cast<float>(icon_size_ + spacing_);
}

float TrayWidget::measure(TextRenderer& text) const {
  (void)text;
  const std::size_t count = service_.items().size();
  if (count == 0) {
    icon_cache_.clear();
    return 0.0F;
  }
  return static_cast<float>(count * icon_size_ + (count - 1) * spacing_);
}

const TrayIcon* TrayWidget::iconFor(const TrayItem& item) const {
  const auto cached = icon_cache_.find(item.key);
  if (cached != icon_cache_.end() && cached->second.revision == item.revision &&
      cached->second.size == static_cast<int>(icon_size_)) {
    return cached->second.icon.valid() ? &cached->second.icon : nullptr;
  }

  const TrayPixmap* pixmap = chooseTrayPixmap(item.pixmaps);
  if (pixmap == nullptr) {
    icon_cache_.erase(item.key);
    return nullptr;
  }

  std::optional<TrayIcon> icon = prepareTrayIcon(*pixmap, static_cast<int>(icon_size_));
  if (!icon) {
    icon_cache_.erase(item.key);
    return nullptr;
  }

  CachedIcon entry;
  entry.revision = item.revision;
  entry.size = static_cast<int>(icon_size_);
  entry.icon = std::move(*icon);
  const auto [iterator, inserted] = icon_cache_.insert_or_assign(item.key, std::move(entry));
  (void)inserted;
  return &iterator->second.icon;
}

void TrayWidget::draw(const WidgetContext& context, float x) const {
  if (context.viewport_width <= 0 || context.viewport_height <= 0) {
    return;
  }

  const std::vector<TrayItem>& items = service_.items();
  if (items.empty()) {
    icon_cache_.clear();
    return;
  }

  for (auto iterator = icon_cache_.begin(); iterator != icon_cache_.end();) {
    const bool present = std::any_of(items.begin(), items.end(), [&iterator](const TrayItem& item) {
      return item.key == iterator->first;
    });
    if (present) {
      ++iterator;
    } else {
      iterator = icon_cache_.erase(iterator);
    }
  }

  const float size = static_cast<float>(icon_size_);
  const float top = (static_cast<float>(context.viewport_height) - size) * 0.5F;
  for (std::size_t index = 0; index < items.size(); ++index) {
    const float item_x = x + static_cast<float>(index) * step();
    if (const TrayIcon* icon = iconFor(items[index]);
        icon != nullptr && context.image_renderer != nullptr) {
      context.image_renderer->draw(icon->rgba, icon->size, icon->size, item_x, top, size, size,
                                   context.viewport_width, context.viewport_height);
      continue;
    }

    if (context.rect_renderer != nullptr && icon_size_ > 2) {
      Color placeholder = context.config.foreground;
      placeholder.a = 70;
      context.rect_renderer->draw(item_x + 1.0F, top + 1.0F, size - 2.0F, size - 2.0F, placeholder,
                                  context.viewport_width, context.viewport_height);
    }
  }
}

bool TrayWidget::handleClick(float local_x, float y, MouseButton button, TextRenderer& text) {
  (void)y;
  (void)text;
  if (button != MouseButton::Left || local_x < 0.0F) {
    return false;
  }

  const std::vector<TrayItem>& items = service_.items();
  if (items.empty()) {
    return false;
  }

  const float width = static_cast<float>(items.size() * icon_size_ + (items.size() - 1) * spacing_);
  if (local_x >= width) {
    return false;
  }

  const std::size_t index = static_cast<std::size_t>(local_x / step());
  if (index >= items.size()) {
    return false;
  }
  const float offset = local_x - static_cast<float>(index) * step();
  if (offset >= static_cast<float>(icon_size_)) {
    return false;
  }

  service_.activate(items[index].key);
  return true;
}

} // namespace obar
