#pragma once

#include <cstddef>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

#include "services/compositor/workspace.h"

namespace obar {

// Builds the sway command that activates a workspace by name. The name is
// rejected if it is empty or contains a newline/CR; backslashes and double
// quotes are escaped for the command string. Returns nullopt when the name is
// not safe to send.
[[nodiscard]] std::optional<std::string> buildWorkspaceActivateCommand(std::string_view name);

// Selects the next (forward) or previous workspace on the focused workspace's
// output, in backend order, wrapping at the ends. Returns nullopt when there is
// no focused workspace or fewer than two workspaces on that output.
[[nodiscard]] std::optional<std::size_t>
findAdjacentWorkspace(const std::vector<Workspace>& workspaces, bool forward);

} // namespace obar
