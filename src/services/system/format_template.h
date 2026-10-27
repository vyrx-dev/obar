#pragma once

#include <functional>
#include <optional>
#include <span>
#include <string>
#include <string_view>

namespace obar {

using TemplateResolver =
    std::function<std::optional<std::string>(std::string_view key, std::string_view spec)>;

[[nodiscard]] std::string formatTemplate(std::string_view format, const TemplateResolver& resolve);

[[nodiscard]] std::optional<std::string>
validateTemplate(std::string_view format, std::span<const std::string_view> allowed_keys);

[[nodiscard]] std::string formatFixed(double value, int precision = 1);

[[nodiscard]] int formatPrecision(std::string_view spec, int fallback = 1);

} // namespace obar
