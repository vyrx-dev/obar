#pragma once

#include <cstddef>
#include <cstdint>
#include <deque>
#include <functional>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

#include "app/poll_source.h"
#include "services/compositor/workspace.h"

namespace obar {

struct SwayIpcFrame;

class SwayBackend : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  SwayBackend() = default;
  ~SwayBackend() override;

  SwayBackend(const SwayBackend&) = delete;
  SwayBackend& operator=(const SwayBackend&) = delete;

  bool initialize(ChangeCallback callback);
  void shutdown();

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

  [[nodiscard]] const std::vector<Workspace>& workspaces() const {
    return workspaces_;
  }
  [[nodiscard]] bool connected() const {
    return connected_;
  }

  bool activateWorkspace(const Workspace& workspace);
  bool focusAdjacentWorkspace(bool forward);

private:
  enum class CommandPhase { Idle, AwaitWorkspaces, AwaitTree, AwaitRunCommand };

  bool connectAndSubscribe();
  [[nodiscard]] std::vector<std::string> socketCandidates() const;
  void closeSockets();
  void scheduleReconnect();
  void handleDisconnect(const char* reason);
  void pumpRequests();
  void sendRunCommand(const std::string& command);
  void handleRunCommandReply(const SwayIpcFrame& frame);
  void enqueueCommand(std::vector<char>& buffer, std::uint32_t type, std::string_view payload);
  void dispatchCommand(short revents);
  void dispatchEvent(short revents);
  void processCommandFrames();
  void processEventFrames();
  bool flushWrites(int fd, std::vector<char>& buffer);
  bool readAvailable(int fd, std::vector<char>& buffer);
  static bool waitForWritable(int fd, int timeout_ms);
  static int connectSocket(const std::string& path, int timeout_ms);

  std::string socket_path_;
  ChangeCallback callback_;
  int command_fd_ = -1;
  int event_fd_ = -1;
  int retry_fd_ = -1;
  bool enabled_ = false;
  bool connected_ = false;
  bool refresh_pending_ = false;
  int backoff_ms_ = 1000;
  CommandPhase command_phase_ = CommandPhase::Idle;
  std::vector<char> command_read_buffer_;
  std::vector<char> command_write_buffer_;
  std::vector<char> event_read_buffer_;
  std::vector<char> event_write_buffer_;
  std::deque<std::string> run_command_queue_;
  std::optional<bool> pending_scroll_forward_;
  std::string outstanding_command_;
  std::vector<Workspace> pending_workspaces_;
  std::vector<Workspace> workspaces_;
};

} // namespace obar
