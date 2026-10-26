#pragma once

#include <string>

#include "services/compositor/workspace.h"
#include "ui/widget.h"

namespace obar {

class SwayBackend;

class WorkspacesWidget : public Widget {
public:
  WorkspacesWidget(SwayBackend& backend, std::string format, WorkspaceScrollAction scroll_up,
                   WorkspaceScrollAction scroll_down);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;
  bool handleClick(float local_x, float y, MouseButton button, TextRenderer& text) override;
  bool handleScroll(float local_x, float y, double delta, TextRenderer& text) override;

private:
  [[nodiscard]] const Workspace* workspaceAt(float local_x, TextRenderer& text) const;

  SwayBackend& backend_;
  std::string format_;
  WorkspaceScrollAction scroll_up_;
  WorkspaceScrollAction scroll_down_;
};

} // namespace obar
