#pragma once

#include <ctime>
#include <string>
#include <string_view>

namespace obar {

[[nodiscard]] std::string formatClock(std::string_view format, const std::tm& time);
[[nodiscard]] bool formatShowsSeconds(std::string_view format) noexcept;

} // namespace obar
