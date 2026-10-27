#pragma once

#include <cstddef>
#include <functional>
#include <optional>
#include <string>
#include <string_view>
#include <unordered_map>
#include <vector>

#include "app/poll_source.h"
#include "services/system/cpu_stat.h"
#include "services/system/disk_stats.h"
#include "services/system/memory_info.h"

namespace obar {

struct SystemSnapshot {
  double cpu_usage_percent = 0.0;
  std::optional<double> temperature_c;
  MemoryInfo memory;
};

class SystemMonitorService : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  SystemMonitorService() = default;
  ~SystemMonitorService() override;

  SystemMonitorService(const SystemMonitorService&) = delete;
  SystemMonitorService& operator=(const SystemMonitorService&) = delete;

  bool initialize(ChangeCallback callback, int interval_seconds,
                  std::vector<std::string> disk_paths, int preferred_thermal_zone = -1);
  void shutdown();

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

  [[nodiscard]] const SystemSnapshot& snapshot() const;
  [[nodiscard]] std::optional<DiskStats> diskStats(std::string_view path) const;

private:
  void sample();
  void disable(const char* message);

  int timer_fd_ = -1;
  int interval_seconds_ = 1;
  int preferred_thermal_zone_ = -1;
  bool active_ = false;
  ChangeCallback callback_;
  std::vector<std::string> disk_paths_;
  SystemSnapshot snapshot_;
  std::unordered_map<std::string, DiskStats> disks_;
  std::optional<CpuTotals> previous_cpu_;
};

} // namespace obar
