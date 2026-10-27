#include "widgets/workspaces.h"

#include <string>
#include <string_view>
#include <utility>

#include "render/rect_renderer.h"
#include "services/compositor/workspace_backend.h"
#include "text/text_renderer.h"

namespace obar {

namespace {

constexpr float kGap = 12.0F;
constexpr float kPaddingX = 6.0F;
constexpr float kPaddingY = 3.0F;
constexpr std::string_view kNameToken = "{name}";

std::string formatWorkspaceName(std::string_view format, std::string_view name) {
  std::string output;
  std::size_t position = 0;
  for (;;) {
    const std::size_t token = format.find(kNameToken, position);
    if (token == std::string_view::npos) {
      output.append(format.substr(position));
      break;
    }
    output.append(format.substr(position, token - position));
    output.append(name);
    position = token + kNameToken.size();
  }
  return output;
}

} // namespace

WorkspacesWidget::WorkspacesWidget(WorkspaceBackend& backend, std::string format,
                                   bool show_all_outputs, WorkspaceScrollAction scroll_up,
                                   WorkspaceScrollAction scroll_down)
    : backend_(backend), format_(std::move(format)), show_all_outputs_(show_all_outputs),
      scroll_up_(scroll_up), scroll_down_(scroll_down) {}

std::vector<const Workspace*> WorkspacesWidget::visibleWorkspaces() const {
  const std::vector<Workspace>& all = backend_.workspaces();
  std::vector<const Workspace*> visible;
  visible.reserve(all.size());

  const Workspace* focused = nullptr;
  if (!show_all_outputs_) {
    for (const Workspace& workspace : all) {
      if (workspace.focused) {
        focused = &workspace;
        break;
      }
    }
  }

  if (focused == nullptr || focused->output.empty()) {
    for (const Workspace& workspace : all) {
      visible.push_back(&workspace);
    }
    return visible;
  }

  for (const Workspace& workspace : all) {
    if (workspace.output == focused->output) {
      visible.push_back(&workspace);
    }
  }
  if (visible.empty()) {
    for (const Workspace& workspace : all) {
      visible.push_back(&workspace);
    }
  }
  return visible;
}

float WorkspacesWidget::measure(TextRenderer& text) const {
  float total = 0.0F;
  bool first = true;
  for (const Workspace* workspace : visibleWorkspaces()) {
    if (!first) {
      total += kGap;
    }
    const std::string label = formatWorkspaceName(format_, workspace->name);
    total += text.measure(label);
    if (workspace->focused) {
      total += 2.0F * kPaddingX;
    }
    first = false;
  }
  return total;
}

void WorkspacesWidget::draw(const WidgetContext& context, float x) const {
  if (context.viewport_width <= 0 || context.viewport_height <= 0) {
    return;
  }

  TextRenderer& text = context.text_renderer;
  const float baseline =
      text.verticallyCenteredBaseline(static_cast<float>(context.viewport_height));
  const float label_height = text.lineHeight();
  const float background_height = label_height + 2.0F * kPaddingY;
  const float background_y =
      static_cast<float>(context.viewport_height) * 0.5F - background_height * 0.5F;

  for (const Workspace* workspace : visibleWorkspaces()) {
    const std::string label = formatWorkspaceName(format_, workspace->name);
    const float label_width = text.measure(label);
    if (workspace->focused && context.rect_renderer != nullptr) {
      context.rect_renderer->draw(x, background_y, label_width + 2.0F * kPaddingX,
                                  background_height, context.config.workspace_active_bg,
                                  context.viewport_width, context.viewport_height);
    }

    Color color = context.config.workspace_empty;
    if (workspace->urgent) {
      color = context.config.workspace_urgent;
    } else if (workspace->focused) {
      color = context.config.workspace_active;
    } else if (workspace->window_count > 0) {
      color = context.config.workspace_occupied;
    }

    const float label_x = workspace->focused ? x + kPaddingX : x;
    text.draw(label, label_x, baseline, color, context.viewport_width, context.viewport_height);

    x += label_width + kGap;
    if (workspace->focused) {
      x += 2.0F * kPaddingX;
    }
  }
}

const Workspace* WorkspacesWidget::workspaceAt(float local_x, TextRenderer& text) const {
  float x = 0.0F;
  for (const Workspace* workspace : visibleWorkspaces()) {
    const std::string label = formatWorkspaceName(format_, workspace->name);
    const float label_width = text.measure(label);
    const float padding = workspace->focused ? 2.0F * kPaddingX : 0.0F;
    if (local_x >= x && local_x < x + label_width + padding) {
      return workspace;
    }
    x += label_width + padding + kGap;
  }
  return nullptr;
}

bool WorkspacesWidget::handleClick(float local_x, float y, MouseButton button, TextRenderer& text) {
  (void)y;
  if (button != MouseButton::Left) {
    return false;
  }
  const Workspace* workspace = workspaceAt(local_x, text);
  if (workspace == nullptr) {
    return false;
  }
  backend_.activateWorkspace(*workspace);
  return true;
}

bool WorkspacesWidget::handleScroll(float local_x, float y, double delta, TextRenderer& text) {
  (void)y;
  if (delta == 0.0 || workspaceAt(local_x, text) == nullptr) {
    return false;
  }
  if (delta > 0.0 && scroll_down_ == WorkspaceScrollAction::FocusNext) {
    return backend_.focusAdjacentWorkspace(true);
  }
  if (delta < 0.0 && scroll_up_ == WorkspaceScrollAction::FocusPrev) {
    return backend_.focusAdjacentWorkspace(false);
  }
  return false;
}

} // namespace obar
