#include "widgets/system.h"

#include <algorithm>
#include <cmath>
#include <cstdint>
#include <optional>
#include <string_view>
#include <utility>

#include "services/system/format_template.h"
#include "services/system/system_monitor_service.h"
#include "text/text_renderer.h"

namespace obar {

namespace {

constexpr double kGib = 1024.0 * 1024.0;

int roundedPercent(double value) {
  return static_cast<int>(std::lround(std::clamp(value, 0.0, 100.0)));
}

std::optional<std::string> formatPercent(std::uint64_t part, std::uint64_t total) {
  if (total == 0) {
    return std::nullopt;
  }
  return std::to_string(
      roundedPercent(100.0 * static_cast<double>(part) / static_cast<double>(total)));
}

std::string formatGib(std::uint64_t bytes, std::string_view spec) {
  return formatFixed(static_cast<double>(bytes) / kGib, formatPrecision(spec));
}

void drawLabel(const WidgetContext& context, float x, const std::string& label,
               const Color& color) {
  if (context.viewport_width <= 0 || context.viewport_height <= 0 || label.empty()) {
    return;
  }
  const float baseline =
      context.text_renderer.verticallyCenteredBaseline(static_cast<float>(context.viewport_height));
  context.text_renderer.draw(label, x, baseline, color, context.viewport_width,
                             context.viewport_height);
}

} // namespace

CpuWidget::CpuWidget(SystemMonitorService& service, std::string format, int critical_threshold)
    : service_(service), format_(std::move(format)), critical_threshold_(critical_threshold) {}

std::string CpuWidget::label() const {
  const double usage = std::clamp(service_.snapshot().cpu_usage_percent, 0.0, 100.0);
  return formatTemplate(
      format_, [usage](std::string_view key, std::string_view) -> std::optional<std::string> {
        if (key == "usage") {
          return std::to_string(static_cast<int>(std::lround(usage)));
        }
        return std::nullopt;
      });
}

float CpuWidget::measure(TextRenderer& text) const {
  return text.measure(label());
}

void CpuWidget::draw(const WidgetContext& context, float x) const {
  const double usage = service_.snapshot().cpu_usage_percent;
  const Color color = usage >= static_cast<double>(critical_threshold_) ? context.config.danger
                                                                        : context.config.foreground;
  drawLabel(context, x, label(), color);
}

TemperatureWidget::TemperatureWidget(SystemMonitorService& service, std::string format,
                                     int critical_threshold)
    : service_(service), format_(std::move(format)), critical_threshold_(critical_threshold) {}

std::string TemperatureWidget::label() const {
  const std::optional<double> temperature = service_.snapshot().temperature_c;
  return formatTemplate(
      format_, [temperature](std::string_view key, std::string_view) -> std::optional<std::string> {
        if (key == "temperatureC" && temperature.has_value()) {
          return std::to_string(static_cast<int>(std::lround(*temperature)));
        }
        return std::nullopt;
      });
}

float TemperatureWidget::measure(TextRenderer& text) const {
  return text.measure(label());
}

void TemperatureWidget::draw(const WidgetContext& context, float x) const {
  const std::optional<double> temperature = service_.snapshot().temperature_c;
  const bool critical =
      temperature.has_value() && *temperature >= static_cast<double>(critical_threshold_);
  drawLabel(context, x, label(), critical ? context.config.danger : context.config.foreground);
}

MemoryWidget::MemoryWidget(SystemMonitorService& service, std::string format)
    : service_(service), format_(std::move(format)) {}

std::string MemoryWidget::label() const {
  const MemoryInfo& memory = service_.snapshot().memory;
  const std::uint64_t total = memory.total_kb;
  const std::uint64_t used = total > memory.available_kb ? total - memory.available_kb : 0;
  const std::uint64_t free = std::min(memory.available_kb, total);
  return formatTemplate(format_,
                        [used, total, free](std::string_view key,
                                            std::string_view spec) -> std::optional<std::string> {
                          if (key == "used") {
                            return formatGib(used * 1024, spec);
                          }
                          if (key == "total") {
                            return formatGib(total * 1024, spec);
                          }
                          if (key == "percentage_used") {
                            return formatPercent(used, total);
                          }
                          if (key == "percentage_free") {
                            return formatPercent(free, total);
                          }
                          return std::nullopt;
                        });
}

float MemoryWidget::measure(TextRenderer& text) const {
  return text.measure(label());
}

void MemoryWidget::draw(const WidgetContext& context, float x) const {
  drawLabel(context, x, label(), context.config.foreground);
}

DiskWidget::DiskWidget(SystemMonitorService& service, std::string format, std::string path)
    : service_(service), format_(std::move(format)), path_(std::move(path)) {}

std::string DiskWidget::label() const {
  const std::optional<DiskStats> stats = service_.diskStats(path_);
  if (!stats.has_value()) {
    return formatTemplate(format_,
                          [](std::string_view, std::string_view) -> std::optional<std::string> {
                            return std::nullopt;
                          });
  }

  const std::uint64_t total = stats->total_bytes;
  const std::uint64_t free = std::min(stats->free_bytes, total);
  const std::uint64_t used = total - free;
  return formatTemplate(format_,
                        [stats, used, total, free](std::string_view key, std::string_view spec)
                            -> std::optional<std::string> {
                          if (key == "percentage_used") {
                            return std::to_string(roundedPercent(stats->used_percent));
                          }
                          if (key == "percentage_free") {
                            return formatPercent(free, total);
                          }
                          if (key == "used") {
                            return formatGib(used, spec);
                          }
                          if (key == "total") {
                            return formatGib(total, spec);
                          }
                          return std::nullopt;
                        });
}

float DiskWidget::measure(TextRenderer& text) const {
  return text.measure(label());
}

void DiskWidget::draw(const WidgetContext& context, float x) const {
  drawLabel(context, x, label(), context.config.foreground);
}

} // namespace obar
