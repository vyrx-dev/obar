#pragma once

#include <string_view>
#include <vector>

#include "services/compositor/workspace.h"

namespace obar {

// Selects the workspaces a single bar may show. A non-empty bar output name is
// authoritative: only exact output matches are returned, even when the result is
// empty. An empty bar output name keeps the startup-compatible focused-output
// fallback. show_all_outputs bypasses filtering.
[[nodiscard]] std::vector<const Workspace*>
visibleWorkspacesForOutput(const std::vector<Workspace>& workspaces, bool show_all_outputs,
                           std::string_view output_name);

} // namespace obar
