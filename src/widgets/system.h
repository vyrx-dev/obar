#pragma once

#include <string>

#include "ui/widget.h"

namespace obar {

class SystemMonitorService;

class CpuWidget : public Widget {
public:
  CpuWidget(SystemMonitorService& service, std::string format, int critical_threshold);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;

private:
  [[nodiscard]] std::string label() const;

  SystemMonitorService& service_;
  std::string format_;
  int critical_threshold_;
};

class TemperatureWidget : public Widget {
public:
  TemperatureWidget(SystemMonitorService& service, std::string format, int critical_threshold);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;

private:
  [[nodiscard]] std::string label() const;

  SystemMonitorService& service_;
  std::string format_;
  int critical_threshold_;
};

class MemoryWidget : public Widget {
public:
  MemoryWidget(SystemMonitorService& service, std::string format);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;

private:
  [[nodiscard]] std::string label() const;

  SystemMonitorService& service_;
  std::string format_;
};

class DiskWidget : public Widget {
public:
  DiskWidget(SystemMonitorService& service, std::string format, std::string path);

  [[nodiscard]] float measure(TextRenderer& text) const override;
  void draw(const WidgetContext& context, float x) const override;

private:
  [[nodiscard]] std::string label() const;

  SystemMonitorService& service_;
  std::string format_;
  std::string path_;
};

} // namespace obar
