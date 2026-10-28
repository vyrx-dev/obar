#include "widgets/workspaces.h"

#include <string>
#include <string_view>
#include <utility>
#include <vector>

#include "render/rect_renderer.h"
#include "services/compositor/workspace_backend.h"
#include "text/text_renderer.h"
#include "widgets/workspace_layout.h"

namespace obar {

namespace {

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

std::vector<WorkspacesWidget::Slot> WorkspacesWidget::computeSlots(TextRenderer& text) const {
  std::vector<Slot> slots;
  const std::vector<const Workspace*> visible = visibleWorkspaces();
  slots.reserve(visible.size());

  float x = 0.0F;
  for (const Workspace* workspace : visible) {
    Slot slot;
    slot.workspace = workspace;
    slot.label = formatWorkspaceName(format_, workspace->name);
    slot.width = workspace_layout::slotWidth(text.measure(slot.label));
    slot.x = x;
    x += slot.width;
    slots.push_back(std::move(slot));
  }
  return slots;
}

float WorkspacesWidget::measure(TextRenderer& text) const {
  const std::vector<Slot> slots = computeSlots(text);
  if (slots.empty()) {
    return 0.0F;
  }
  const Slot& last = slots.back();
  return last.x + last.width;
}

void WorkspacesWidget::draw(const WidgetContext& context, float x) const {
  if (context.viewport_width <= 0 || context.viewport_height <= 0) {
    return;
  }

  TextRenderer& text = context.text_renderer;
  const std::vector<Slot> slots = computeSlots(text);

  const float baseline =
      text.verticallyCenteredBaseline(static_cast<float>(context.viewport_height));
  const float label_height = text.lineHeight();

  const Slot* active = nullptr;
  for (const Slot& slot : slots) {
    if (slot.workspace->focused) {
      active = &slot;
      break;
    }
  }

  if (active != nullptr && context.rect_renderer != nullptr) {
    const workspace_layout::HighlightGeometry highlight =
        workspace_layout::highlightGeometry(active->x, active->width, label_height);
    const float background_y =
        static_cast<float>(context.viewport_height) * 0.5F - highlight.height * 0.5F;
    context.rect_renderer->draw(x + highlight.x, background_y, highlight.width, highlight.height,
                                context.config.workspace_active_bg, context.viewport_width,
                                context.viewport_height);
  }

  for (const Slot& slot : slots) {
    Color color = context.config.workspace_empty;
    if (slot.workspace->urgent) {
      color = context.config.workspace_urgent;
    } else if (slot.workspace->focused) {
      color = context.config.workspace_active;
    } else if (slot.workspace->window_count > 0) {
      color = context.config.workspace_occupied;
    }

    text.draw(slot.label, x + slot.x + workspace_layout::textOffset(), baseline, color,
              context.viewport_width, context.viewport_height);
  }
}

const Workspace* WorkspacesWidget::workspaceAt(float local_x, TextRenderer& text) const {
  for (const Slot& slot : computeSlots(text)) {
    if (local_x >= slot.x && local_x < slot.x + slot.width) {
      return slot.workspace;
    }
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
