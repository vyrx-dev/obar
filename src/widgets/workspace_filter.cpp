#include "widgets/workspace_filter.h"

namespace obar {

std::vector<const Workspace*> visibleWorkspacesForOutput(const std::vector<Workspace>& workspaces,
                                                         bool show_all_outputs,
                                                         std::string_view output_name) {
  std::vector<const Workspace*> visible;
  visible.reserve(workspaces.size());

  if (show_all_outputs) {
    for (const Workspace& workspace : workspaces) {
      visible.push_back(&workspace);
    }
    return visible;
  }

  if (!output_name.empty()) {
    for (const Workspace& workspace : workspaces) {
      if (workspace.output == output_name) {
        visible.push_back(&workspace);
      }
    }
    return visible;
  }

  const Workspace* focused = nullptr;
  for (const Workspace& workspace : workspaces) {
    if (workspace.focused) {
      focused = &workspace;
      break;
    }
  }

  if (focused == nullptr || focused->output.empty()) {
    for (const Workspace& workspace : workspaces) {
      visible.push_back(&workspace);
    }
    return visible;
  }

  for (const Workspace& workspace : workspaces) {
    if (workspace.output == focused->output) {
      visible.push_back(&workspace);
    }
  }
  if (visible.empty()) {
    for (const Workspace& workspace : workspaces) {
      visible.push_back(&workspace);
    }
  }
  return visible;
}

} // namespace obar
