#pragma once

#include <cstdint>
#include <string>
#include <string_view>
#include <unordered_map>
#include <vector>

#include "services/compositor/workspace.h"

namespace obar {

// Window counts are keyed by output and name so identically named workspaces on
// different outputs are never merged. Multi-output display filtering is still
// deferred; this only keeps the counts correct.
[[nodiscard]] std::string swayWorkspaceKey(std::string_view output, std::string_view name);

bool parseSwayWorkspaces(std::string_view json, std::vector<Workspace>& out);
bool parseSwayWindowCounts(std::string_view json,
                           std::unordered_map<std::string, std::uint32_t>& out);
bool parseSwaySuccess(std::string_view json);

} // namespace obar
