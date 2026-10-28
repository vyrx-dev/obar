#pragma once

#include <pulse/pulseaudio.h>

#include <chrono>
#include <cstddef>
#include <cstdint>
#include <functional>
#include <string>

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
  bool createContext();
  void pump();
  void resetContext();
  void requestServerInfo();
  void requestSinkInfoByName(const std::string& name);
  void requestSinkInfoByIndex(std::uint32_t index);
  void applySinkInfo(const pa_sink_info& info);
  void updateSnapshot(VolumeSnapshot next);
  void logDisconnectedOnce();

  static void contextStateCallback(pa_context* context, void* userdata);
  static void subscribeCallback(pa_context* context, pa_subscription_event_type_t type,
                                std::uint32_t index, void* userdata);
  static void serverInfoCallback(pa_context* context, const pa_server_info* info, void* userdata);
  static void sinkInfoCallback(pa_context* context, const pa_sink_info* info, int eol,
                               void* userdata);
  static void setVolumeCallback(pa_context* context, int success, void* userdata);

  pa_mainloop* mainloop_ = nullptr;
  pa_context* context_ = nullptr;
  int timer_fd_ = -1;
  bool active_ = false;
  bool failure_logged_ = false;
  bool reset_pending_ = false;
  bool have_cvolume_ = false;
  pa_cvolume cvolume_{};
  std::uint32_t tracked_index_ = PA_INVALID_INDEX;
  VolumeSnapshot snapshot_;
  ChangeCallback callback_;
  std::chrono::steady_clock::time_point retry_at_{};
  std::chrono::steady_clock::time_point server_info_retry_at_{};
};

} // namespace obar
