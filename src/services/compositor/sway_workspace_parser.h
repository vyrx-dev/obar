#pragma once

#include <cstdint>
#include <string>
#include <string_view>
#include <unordered_map>
#include <vector>

#include "services/compositor/workspace.h"

namespace obar {

bool parseSwayWorkspaces(std::string_view json, std::vector<Workspace>& out);
bool parseSwayWindowCounts(std::string_view json,
                           std::unordered_map<std::string, std::uint32_t>& out);
bool parseSwaySuccess(std::string_view json);

} // namespace obar
