#include "widgets/workspaces.h"

#include "bar/bar.h"
#include "render/rect_renderer.h"
#include "text/text_renderer.h"

namespace obar {

namespace {

constexpr float kStartX = 8.0F;
constexpr float kGap = 12.0F;
constexpr float kPaddingX = 6.0F;
constexpr float kPaddingY = 3.0F;

} // namespace

void drawWorkspaces(const std::vector<Workspace>& workspaces, TextRenderer& text,
                    RectRenderer& rect, const BarConfig& config, int viewport_width,
                    int viewport_height) {
  if (viewport_width <= 0 || viewport_height <= 0) {
    return;
  }

  const float baseline = text.verticallyCenteredBaseline(static_cast<float>(viewport_height));
  const float label_height = text.lineHeight();
  const float background_height = label_height + 2.0F * kPaddingY;
  const float background_y = static_cast<float>(viewport_height) * 0.5F - background_height * 0.5F;

  float x = kStartX;
  for (const Workspace& workspace : workspaces) {
    if (workspace.name.empty()) {
      continue;
    }

    const float label_width = text.measure(workspace.name);
    if (workspace.focused) {
      rect.draw(x, background_y, label_width + 2.0F * kPaddingX, background_height,
                config.workspace_active_bg, viewport_width, viewport_height);
    }

    Color color = config.workspace_empty;
    if (workspace.urgent) {
      color = config.workspace_urgent;
    } else if (workspace.focused) {
      color = config.workspace_active;
    } else if (workspace.window_count > 0) {
      color = config.workspace_occupied;
    }

    const float label_x = workspace.focused ? x + kPaddingX : x;
    text.draw(workspace.name, label_x, baseline, color, viewport_width, viewport_height);

    x += label_width + kGap;
    if (workspace.focused) {
      x += 2.0F * kPaddingX;
    }
  }
}

} // namespace obar
