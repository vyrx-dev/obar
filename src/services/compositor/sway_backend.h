#pragma once

#include <cstddef>
#include <cstdint>
#include <functional>
#include <string>
#include <string_view>
#include <vector>

#include "app/poll_source.h"
#include "services/compositor/workspace.h"

namespace obar {

class SwayBackend : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  SwayBackend() = default;
  ~SwayBackend() override;

  SwayBackend(const SwayBackend&) = delete;
  SwayBackend& operator=(const SwayBackend&) = delete;

  bool initialize(ChangeCallback callback);
  void shutdown();

  [[nodiscard]] int pollFd() const override;
  [[nodiscard]] short pollEvents() const override;
  void dispatch(short revents) override;

  [[nodiscard]] const std::vector<Workspace>& workspaces() const {
    return workspaces_;
  }
  [[nodiscard]] bool connected() const {
    return connected_;
  }

private:
  bool connectAndSubscribe();
  void closeSockets();
  void scheduleReconnect();
  void handleDisconnect(const char* reason);
  bool refresh();
  bool readEvents();
  bool subscribe();
  bool request(int fd, std::uint32_t type, std::string_view payload, std::string& reply);
  bool readMessage(int fd, std::string& payload);
  bool readExact(int fd, void* data, std::size_t length);
  bool writeExact(int fd, const void* data, std::size_t length);
  static bool waitFor(int fd, short events);
  static int connectSocket(const std::string& path);

  std::string socket_path_;
  ChangeCallback callback_;
  int command_fd_ = -1;
  int event_fd_ = -1;
  int retry_fd_ = -1;
  bool enabled_ = false;
  bool connected_ = false;
  bool refresh_pending_ = false;
  int backoff_ms_ = 1000;
  std::vector<char> event_buffer_;
  std::vector<Workspace> workspaces_;
};

} // namespace obar
