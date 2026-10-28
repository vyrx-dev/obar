#pragma once

#include <string>
#include <vector>

#include "services/compositor/workspace.h"
#include "ui/widget.h"

namespace obar {

class WorkspaceBackend;

class WorkspacesWidget : public Widget {
public:
  WorkspacesWidget(WorkspaceBackend& backend, std::string format, std::string output_name,
                   bool show_all_outputs, WorkspaceScrollAction scroll_up,
                   WorkspaceScrollAction scroll_down);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;
  bool handleClick(float local_x, float y, MouseButton button, TextRenderer& text) override;
  bool handleScroll(float local_x, float y, double delta, TextRenderer& text) override;

private:
  struct Slot {
    const Workspace* workspace = nullptr;
    std::string label;
    float x = 0.0F;
    float width = 0.0F;
  };

  [[nodiscard]] const Workspace* workspaceAt(float local_x, TextRenderer& text) const;
  [[nodiscard]] std::vector<const Workspace*> visibleWorkspaces() const;
  [[nodiscard]] std::vector<Slot> computeSlots(TextRenderer& text) const;

  WorkspaceBackend& backend_;
  std::string format_;
  std::string output_name_;
  bool show_all_outputs_ = false;
  WorkspaceScrollAction scroll_up_;
  WorkspaceScrollAction scroll_down_;
};

} // namespace obar
