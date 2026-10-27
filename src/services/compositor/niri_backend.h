#pragma once

#include <cstddef>
#include <cstdint>
#include <deque>
#include <string>
#include <vector>

#include "services/compositor/niri_state.h"
#include "services/compositor/workspace_backend.h"

namespace obar {

class NiriBackend final : public WorkspaceBackend {
public:
  NiriBackend() = default;
  ~NiriBackend() override;

  NiriBackend(const NiriBackend&) = delete;
  NiriBackend& operator=(const NiriBackend&) = delete;

  bool initialize(ChangeCallback callback) override;
  void shutdown() override;

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

  [[nodiscard]] const std::vector<Workspace>& workspaces() const override {
    return state_.workspaces();
  }
  [[nodiscard]] bool connected() const override {
    return connected_;
  }

  bool activateWorkspace(const Workspace& workspace) override;
  bool focusAdjacentWorkspace(bool forward) override;

private:
  struct Action {
    std::string payload;
    bool coalescible = false;
  };

  bool connectAndSubscribe();
  void closeSockets();
  void scheduleReconnect();
  void handleDisconnect(const char* reason);
  void dispatchEvent(short revents);
  void dispatchAction(short revents);
  void processEventLines();
  void processActionLines();
  void enqueueAction(std::string payload, bool coalescible);
  void pumpActions();
  bool flushWrites(int fd, std::vector<char>& buffer);
  bool readAvailable(int fd, std::vector<char>& buffer);
  static bool waitForWritable(int fd, int timeout_ms);
  static int connectSocket(const std::string& path, int timeout_ms);

  ChangeCallback callback_;
  NiriState state_;
  int event_fd_ = -1;
  int action_fd_ = -1;
  int retry_fd_ = -1;
  bool enabled_ = false;
  bool connected_ = false;
  int backoff_ms_ = 1000;
  std::vector<char> event_read_buffer_;
  std::vector<char> event_write_buffer_;
  std::vector<char> action_read_buffer_;
  std::vector<char> action_write_buffer_;
  std::deque<Action> action_queue_;
  bool action_outstanding_ = false;
  bool outstanding_coalescible_ = false;
  bool coalescible_pending_ = false;
};

} // namespace obar
