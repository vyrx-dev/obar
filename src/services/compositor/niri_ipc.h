#pragma once

#include <cstdint>
#include <string>
#include <string_view>

namespace obar {

std::string niriFocusWorkspaceRequest(std::uint64_t id);
std::string niriFocusUpRequest();
std::string niriFocusDownRequest();

enum class NiriReply { Ok, Err, Invalid };

NiriReply parseNiriReply(std::string_view line, std::string& error);

} // namespace obar
