#pragma once

#include <poll.h>
#include <pulse/pulseaudio.h>

#include <chrono>
#include <cstddef>
#include <cstdint>
#include <functional>
#include <string>
#include <vector>

#include "app/poll_source.h"
#include "services/audio/volume_state.h"

namespace obar {

class VolumeService : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  VolumeService() = default;
  ~VolumeService() override;

  VolumeService(const VolumeService&) = delete;
  VolumeService& operator=(const VolumeService&) = delete;

  bool initialize(ChangeCallback callback);
  void shutdown();

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

  [[nodiscard]] const VolumeSnapshot& snapshot() const {
    return snapshot_;
  }

  bool adjustVolume(int delta_percent);

private:
  struct SinkCandidate {
    std::uint32_t index = PA_INVALID_INDEX;
    std::string name;
    bool muted = false;
    pa_cvolume volume{};
  };

  bool createContext();
  void pump();
  void armTimer(int delay_ms);
  void scheduleFastPump();
  void resetContext();
  void requestServerInfo();
  void requestSinkInfoByName(const std::string& name);
  void requestSinkInfoByIndex(std::uint32_t index);
  void requestSinkInfoList();
  void applySinkInfo(const pa_sink_info& info);
  void applySinkData(std::uint32_t index, const std::string& name, bool muted,
                     const pa_cvolume& volume);
  void scheduleSinkLookupRetry();
  void updateSnapshot(VolumeSnapshot next);
  void logDisconnectedOnce();
  void logSinkLookupFailureOnce(const char* message);
  void capturePollFds(const struct pollfd* fds, unsigned long count);

  static int pollCallback(struct pollfd* fds, unsigned long count, int timeout, void* userdata);
  static void contextStateCallback(pa_context* context, void* userdata);
  static void subscribeCallback(pa_context* context, pa_subscription_event_type_t type,
                                std::uint32_t index, void* userdata);
  static void serverInfoCallback(pa_context* context, const pa_server_info* info, void* userdata);
  static void sinkInfoCallback(pa_context* context, const pa_sink_info* info, int eol,
                               void* userdata);
  static void sinkListCallback(pa_context* context, const pa_sink_info* info, int eol,
                               void* userdata);
  static void setVolumeCallback(pa_context* context, int success, void* userdata);

  pa_mainloop* mainloop_ = nullptr;
  pa_context* context_ = nullptr;
  int timer_fd_ = -1;
  bool active_ = false;
  bool failure_logged_ = false;
  bool lookup_failure_logged_ = false;
  bool reset_pending_ = false;
  bool have_cvolume_ = false;
  bool sink_list_pending_ = false;
  bool optimistic_pending_ = false;
  int optimistic_volume_ = 0;
  pa_cvolume cvolume_{};
  std::uint32_t tracked_index_ = PA_INVALID_INDEX;
  std::string default_sink_name_;
  std::vector<SinkCandidate> sink_candidates_;
  std::vector<struct pollfd> pulse_pollfds_;
  VolumeSnapshot snapshot_;
  ChangeCallback callback_;
  std::chrono::steady_clock::time_point retry_at_{};
  std::chrono::steady_clock::time_point server_info_retry_at_{};
  std::chrono::steady_clock::time_point optimistic_until_{};
  std::chrono::steady_clock::time_point fast_pump_until_{};
};

} // namespace obar
