#include "services/compositor/sway_backend.h"

#include <dirent.h>
#include <fcntl.h>
#include <poll.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/timerfd.h>
#include <sys/un.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <unordered_map>
#include <utility>

#include "services/compositor/sway_ipc.h"
#include "services/compositor/sway_workspace_parser.h"
#include "services/compositor/workspace_actions.h"

namespace obar {

namespace {

constexpr std::uint32_t kIpcRunCommand = 0;
constexpr std::uint32_t kIpcGetWorkspaces = 1;
constexpr std::uint32_t kIpcSubscribe = 2;
constexpr std::uint32_t kIpcGetTree = 4;
constexpr std::uint32_t kEventWorkspace = 0x80000000U;
constexpr std::uint32_t kEventWindow = 0x80000003U;

constexpr int kConnectTimeoutMs = 50;
constexpr std::size_t kMaxConnectCandidates = 8;
constexpr int kMaxBackoffMs = 30000;

bool sameWorkspaces(const std::vector<Workspace>& left, const std::vector<Workspace>& right) {
  if (left.size() != right.size()) {
    return false;
  }
  for (std::size_t index = 0; index < left.size(); ++index) {
    const Workspace& a = left[index];
    const Workspace& b = right[index];
    if (a.name != b.name || a.num != b.num || a.focused != b.focused || a.visible != b.visible ||
        a.urgent != b.urgent || a.output != b.output || a.window_count != b.window_count) {
      return false;
    }
  }
  return true;
}

} // namespace

SwayBackend::~SwayBackend() {
  shutdown();
}

bool SwayBackend::initialize(ChangeCallback callback) {
  callback_ = std::move(callback);

  const char* path = std::getenv("SWAYSOCK");
  if (path == nullptr || *path == '\0') {
    std::fprintf(stderr, "obar: [compositor/sway] SWAYSOCK is not set; workspaces disabled\n");
    enabled_ = false;
    return true;
  }

  socket_path_ = path;
  enabled_ = true;
  retry_fd_ = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
  if (retry_fd_ < 0) {
    std::fprintf(stderr, "obar: [compositor/sway] timerfd_create failed: %s; workspaces disabled\n",
                 std::strerror(errno));
    enabled_ = false;
    return true;
  }

  if (!connectAndSubscribe()) {
    std::fprintf(stderr,
                 "obar: [compositor/sway] cannot connect to %s; retrying in the background\n",
                 socket_path_.c_str());
    scheduleReconnect();
    return true;
  }

  return true;
}

bool SwayBackend::activateWorkspace(const Workspace& workspace) {
  if (!enabled_ || !connected_) {
    return false;
  }
  const std::optional<std::string> command = buildWorkspaceActivateCommand(workspace.name);
  if (!command) {
    std::fprintf(stderr,
                 "obar: [compositor/sway] cannot activate a workspace with an empty or unsafe "
                 "name\n");
    return false;
  }
  run_command_queue_.push_back(*command);
  pumpRequests();
  return true;
}

bool SwayBackend::focusAdjacentWorkspace(bool forward) {
  if (!enabled_ || !connected_) {
    return false;
  }
  if (!findAdjacentWorkspace(workspaces_, forward)) {
    return false;
  }

  // Only one command may be outstanding. Repeated scroll events collapse into
  // the latest direction instead of growing an unbounded queue.
  pending_scroll_forward_ = forward;
  pumpRequests();
  return true;
}

void SwayBackend::shutdown() {
  enabled_ = false;
  closeSockets();
  if (retry_fd_ >= 0) {
    close(retry_fd_);
    retry_fd_ = -1;
  }
}

std::size_t SwayBackend::pollSourceCount() const {
  if (!enabled_) {
    return 0;
  }
  return connected_ ? 2 : 1;
}

int SwayBackend::pollFd(std::size_t index) const {
  if (!enabled_) {
    return -1;
  }
  if (!connected_) {
    return index == 0 ? retry_fd_ : -1;
  }
  if (index == 0) {
    return command_fd_;
  }
  return index == 1 ? event_fd_ : -1;
}

short SwayBackend::pollEvents(std::size_t index) const {
  if (!enabled_) {
    return 0;
  }
  if (!connected_) {
    return POLLIN;
  }
  const std::vector<char>& writes = index == 0 ? command_write_buffer_ : event_write_buffer_;
  short events = POLLIN;
  if (!writes.empty()) {
    events |= POLLOUT;
  }
  return events;
}

void SwayBackend::dispatch(std::size_t index, short revents) {
  if (!enabled_) {
    return;
  }

  if (!connected_) {
    if (index != 0 || retry_fd_ < 0 || (revents & POLLIN) == 0) {
      return;
    }
    std::uint64_t expirations = 0;
    while (read(retry_fd_, &expirations, sizeof(expirations)) < 0 && errno == EINTR) {
    }
    if (!connectAndSubscribe()) {
      scheduleReconnect();
    }
    return;
  }

  if (index == 0) {
    dispatchCommand(revents);
  } else if (index == 1) {
    dispatchEvent(revents);
  }

  pumpRequests();
}

void SwayBackend::dispatchCommand(short revents) {
  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    handleDisconnect("command socket closed");
    return;
  }
  if ((revents & POLLOUT) != 0 && !flushWrites(command_fd_, command_write_buffer_)) {
    handleDisconnect("command write failed");
    return;
  }
  if ((revents & POLLIN) != 0) {
    if (!readAvailable(command_fd_, command_read_buffer_)) {
      handleDisconnect("command read failed");
      return;
    }
    processCommandFrames();
  }
}

void SwayBackend::dispatchEvent(short revents) {
  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    handleDisconnect("event socket closed");
    return;
  }
  if ((revents & POLLOUT) != 0 && !flushWrites(event_fd_, event_write_buffer_)) {
    handleDisconnect("event write failed");
    return;
  }
  if ((revents & POLLIN) != 0) {
    if (!readAvailable(event_fd_, event_read_buffer_)) {
      handleDisconnect("event read failed");
      return;
    }
    processEventFrames();
  }
}

bool SwayBackend::connectAndSubscribe() {
  closeSockets();

  const std::vector<std::string> candidates = socketCandidates();
  std::size_t attempts = 0;
  for (const std::string& path : candidates) {
    if (attempts++ >= kMaxConnectCandidates) {
      break;
    }
    const int command_fd = connectSocket(path, kConnectTimeoutMs);
    if (command_fd < 0) {
      continue;
    }
    const int event_fd = connectSocket(path, kConnectTimeoutMs);
    if (event_fd < 0) {
      close(command_fd);
      continue;
    }

    socket_path_ = path;
    command_fd_ = command_fd;
    event_fd_ = event_fd;
    command_phase_ = CommandPhase::Idle;
    command_read_buffer_.clear();
    command_write_buffer_.clear();
    event_read_buffer_.clear();
    event_write_buffer_.clear();
    run_command_queue_.clear();
    pending_scroll_forward_.reset();
    outstanding_command_.clear();
    pending_workspaces_.clear();
    connected_ = true;
    backoff_ms_ = 1000;

    if (retry_fd_ >= 0) {
      itimerspec timer{};
      timerfd_settime(retry_fd_, 0, &timer, nullptr);
    }

    enqueueCommand(event_write_buffer_, kIpcSubscribe, R"(["workspace","window"])");
    if (!flushWrites(event_fd_, event_write_buffer_)) {
      closeSockets();
      continue;
    }

    refresh_pending_ = true;
    pumpRequests();
    if (!connected_) {
      continue;
    }
    return true;
  }
  return false;
}

std::vector<std::string> SwayBackend::socketCandidates() const {
  std::vector<std::string> paths;
  const auto add = [&paths](std::string path) {
    if (path.empty() || std::find(paths.begin(), paths.end(), path) != paths.end()) {
      return;
    }
    paths.push_back(std::move(path));
  };

  // Re-read the environment on every reconnect: sway restart usually creates a
  // new pid-named socket even though the inherited SWAYSOCK is now stale.
  if (const char* sway_socket = std::getenv("SWAYSOCK");
      sway_socket != nullptr && *sway_socket != '\0') {
    add(sway_socket);
  }

  const char* runtime = std::getenv("XDG_RUNTIME_DIR");
  if (runtime == nullptr || *runtime == '\0') {
    return paths;
  }

  DIR* directory = opendir(runtime);
  if (directory == nullptr) {
    return paths;
  }

  std::vector<std::pair<long long, std::string>> found;
  while (dirent* entry = readdir(directory)) {
    const std::string name = entry->d_name;
    constexpr std::string_view kPrefix = "sway-ipc.";
    constexpr std::string_view kSuffix = ".sock";
    if (name.size() <= kPrefix.size() + kSuffix.size() ||
        name.compare(0, kPrefix.size(), kPrefix) != 0 ||
        name.compare(name.size() - kSuffix.size(), kSuffix.size(), kSuffix) != 0) {
      continue;
    }
    std::string full_path = std::string(runtime) + "/" + name;
    struct stat status{};
    long long modified = 0;
    if (stat(full_path.c_str(), &status) == 0) {
      modified = static_cast<long long>(status.st_mtim.tv_sec) * 1000000000LL +
                 static_cast<long long>(status.st_mtim.tv_nsec);
    }
    found.emplace_back(modified, std::move(full_path));
  }
  closedir(directory);

  std::sort(found.begin(), found.end(), [](const auto& left, const auto& right) {
    if (left.first != right.first) {
      return left.first > right.first;
    }
    return left.second > right.second;
  });
  for (auto& candidate : found) {
    add(std::move(candidate.second));
  }
  return paths;
}

void SwayBackend::closeSockets() {
  if (command_fd_ >= 0) {
    close(command_fd_);
    command_fd_ = -1;
  }
  if (event_fd_ >= 0) {
    close(event_fd_);
    event_fd_ = -1;
  }
  connected_ = false;
  refresh_pending_ = false;
  command_phase_ = CommandPhase::Idle;
  command_read_buffer_.clear();
  command_write_buffer_.clear();
  event_read_buffer_.clear();
  event_write_buffer_.clear();
  run_command_queue_.clear();
  pending_scroll_forward_.reset();
  outstanding_command_.clear();
  pending_workspaces_.clear();
}

void SwayBackend::scheduleReconnect() {
  if (retry_fd_ < 0) {
    return;
  }

  itimerspec timer{};
  timer.it_value.tv_sec = backoff_ms_ / 1000;
  timer.it_value.tv_nsec = static_cast<long>(backoff_ms_ % 1000) * 1000000L;
  timerfd_settime(retry_fd_, 0, &timer, nullptr);
  backoff_ms_ = std::min(backoff_ms_ * 2, kMaxBackoffMs);
}

void SwayBackend::handleDisconnect(const char* reason) {
  if (connected_) {
    std::fprintf(stderr, "obar: [compositor/sway] disconnected: %s\n", reason);
  }
  closeSockets();
  if (enabled_) {
    scheduleReconnect();
  }
}

void SwayBackend::pumpRequests() {
  if (!connected_ || command_phase_ != CommandPhase::Idle) {
    return;
  }

  if (!run_command_queue_.empty()) {
    const std::string command = std::move(run_command_queue_.front());
    run_command_queue_.pop_front();
    sendRunCommand(command);
    return;
  }

  if (refresh_pending_) {
    refresh_pending_ = false;
    command_phase_ = CommandPhase::AwaitWorkspaces;
    enqueueCommand(command_write_buffer_, kIpcGetWorkspaces, {});
    if (!flushWrites(command_fd_, command_write_buffer_)) {
      handleDisconnect("GET_WORKSPACES write failed");
    }
    return;
  }

  if (pending_scroll_forward_) {
    const bool forward = *pending_scroll_forward_;
    pending_scroll_forward_.reset();
    const std::optional<std::size_t> target = findAdjacentWorkspace(workspaces_, forward);
    if (!target) {
      return;
    }
    const std::optional<std::string> command =
        buildWorkspaceActivateCommand(workspaces_[*target].name);
    if (command) {
      sendRunCommand(*command);
    }
  }
}

void SwayBackend::sendRunCommand(const std::string& command) {
  command_phase_ = CommandPhase::AwaitRunCommand;
  outstanding_command_ = command;
  enqueueCommand(command_write_buffer_, kIpcRunCommand, command);
  if (!flushWrites(command_fd_, command_write_buffer_)) {
    handleDisconnect("RUN_COMMAND write failed");
  }
}

void SwayBackend::handleRunCommandReply(const SwayIpcFrame& frame) {
  if (frame.type != kIpcRunCommand) {
    handleDisconnect("unexpected RUN_COMMAND reply type");
    return;
  }
  if (!parseSwaySuccess(frame.payload)) {
    std::fprintf(stderr, "obar: [compositor/sway] command failed: %s\n",
                 outstanding_command_.c_str());
  }
  outstanding_command_.clear();
  command_phase_ = CommandPhase::Idle;
  refresh_pending_ = true;
  pumpRequests();
}

void SwayBackend::enqueueCommand(std::vector<char>& buffer, std::uint32_t type,
                                 std::string_view payload) {
  std::vector<char> frame = encodeSwayIpcRequest(type, payload);
  buffer.insert(buffer.end(), frame.begin(), frame.end());
}

void SwayBackend::processCommandFrames() {
  for (;;) {
    if (command_read_buffer_.empty()) {
      return;
    }
    SwayIpcFrame frame;
    std::size_t consumed = 0;
    const SwayIpcParseStatus status = parseSwayIpcFrame(
        std::string_view(command_read_buffer_.data(), command_read_buffer_.size()), frame,
        consumed);
    if (status == SwayIpcParseStatus::NeedMore) {
      return;
    }
    if (status == SwayIpcParseStatus::Malformed) {
      handleDisconnect("malformed command frame");
      return;
    }
    if (status == SwayIpcParseStatus::Oversized) {
      handleDisconnect("oversized command frame");
      return;
    }
    command_read_buffer_.erase(command_read_buffer_.begin(),
                               command_read_buffer_.begin() +
                                   static_cast<std::ptrdiff_t>(consumed));

    if (command_phase_ == CommandPhase::Idle) {
      handleDisconnect("unexpected command reply");
      return;
    }

    if (command_phase_ == CommandPhase::AwaitRunCommand) {
      handleRunCommandReply(frame);
      if (!connected_) {
        return;
      }
      continue;
    }

    if (command_phase_ == CommandPhase::AwaitWorkspaces) {
      if (frame.type != kIpcGetWorkspaces) {
        handleDisconnect("unexpected GET_WORKSPACES reply type");
        return;
      }
      std::vector<Workspace> parsed;
      if (!parseSwayWorkspaces(frame.payload, parsed)) {
        handleDisconnect("malformed GET_WORKSPACES reply");
        return;
      }
      pending_workspaces_ = std::move(parsed);
      command_phase_ = CommandPhase::AwaitTree;
      enqueueCommand(command_write_buffer_, kIpcGetTree, {});
      if (!flushWrites(command_fd_, command_write_buffer_)) {
        handleDisconnect("GET_TREE write failed");
        return;
      }
      continue;
    }

    if (frame.type != kIpcGetTree) {
      handleDisconnect("unexpected GET_TREE reply type");
      return;
    }
    std::unordered_map<std::string, std::uint32_t> window_counts;
    if (!parseSwayWindowCounts(frame.payload, window_counts)) {
      handleDisconnect("malformed GET_TREE reply");
      return;
    }
    for (Workspace& workspace : pending_workspaces_) {
      const auto found = window_counts.find(swayWorkspaceKey(workspace.output, workspace.name));
      workspace.window_count = found != window_counts.end() ? found->second : 0;
    }

    command_phase_ = CommandPhase::Idle;
    if (!sameWorkspaces(workspaces_, pending_workspaces_)) {
      workspaces_ = std::move(pending_workspaces_);
      pending_workspaces_.clear();
      if (callback_) {
        callback_();
      }
    } else {
      pending_workspaces_.clear();
    }
    pumpRequests();
  }
}

void SwayBackend::processEventFrames() {
  for (;;) {
    if (event_read_buffer_.empty()) {
      return;
    }
    SwayIpcFrame frame;
    std::size_t consumed = 0;
    const SwayIpcParseStatus status = parseSwayIpcFrame(
        std::string_view(event_read_buffer_.data(), event_read_buffer_.size()), frame, consumed);
    if (status == SwayIpcParseStatus::NeedMore) {
      return;
    }
    if (status == SwayIpcParseStatus::Malformed) {
      handleDisconnect("malformed event frame");
      return;
    }
    if (status == SwayIpcParseStatus::Oversized) {
      handleDisconnect("oversized event frame");
      return;
    }
    event_read_buffer_.erase(event_read_buffer_.begin(),
                             event_read_buffer_.begin() + static_cast<std::ptrdiff_t>(consumed));

    if (frame.type == kIpcSubscribe) {
      if (!parseSwaySuccess(frame.payload)) {
        handleDisconnect("SUBSCRIBE was rejected");
        return;
      }
    } else if (frame.type == kEventWorkspace || frame.type == kEventWindow) {
      refresh_pending_ = true;
    }
  }
}

bool SwayBackend::flushWrites(int fd, std::vector<char>& buffer) {
  while (!buffer.empty()) {
    // MSG_NOSIGNAL prevents a write to a closed compositor socket from raising
    // SIGPIPE; SIGPIPE is also ignored process-wide in main as a second guard.
    const ssize_t result = send(fd, buffer.data(), buffer.size(), MSG_NOSIGNAL);
    if (result > 0) {
      buffer.erase(buffer.begin(), buffer.begin() + result);
      continue;
    }
    if (result < 0 && errno == EINTR) {
      continue;
    }
    if (result < 0 && (errno == EAGAIN || errno == EWOULDBLOCK)) {
      return true;
    }
    return false;
  }
  return true;
}

bool SwayBackend::readAvailable(int fd, std::vector<char>& buffer) {
  for (;;) {
    char chunk[8192];
    const ssize_t bytes = recv(fd, chunk, sizeof(chunk), 0);
    if (bytes > 0) {
      const std::size_t received = static_cast<std::size_t>(bytes);
      if (buffer.size() + received > kSwayIpcMaxMessageBytes + kSwayIpcHeaderSize) {
        return false;
      }
      buffer.insert(buffer.end(), chunk, chunk + received);
      continue;
    }
    if (bytes == 0) {
      return false;
    }
    if (errno == EINTR) {
      continue;
    }
    if (errno == EAGAIN || errno == EWOULDBLOCK) {
      return true;
    }
    return false;
  }
}

bool SwayBackend::waitForWritable(int fd, int timeout_ms) {
  pollfd descriptor{.fd = fd, .events = POLLOUT, .revents = 0};
  int ready = 0;
  do {
    ready = poll(&descriptor, 1, timeout_ms);
  } while (ready < 0 && errno == EINTR);
  return ready > 0 && (descriptor.revents & POLLOUT) != 0;
}

int SwayBackend::connectSocket(const std::string& path, int timeout_ms) {
  sockaddr_un address{};
  if (path.size() >= sizeof(address.sun_path)) {
    return -1;
  }

  const int fd = socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC | SOCK_NONBLOCK, 0);
  if (fd < 0) {
    return -1;
  }

  address.sun_family = AF_UNIX;
  std::memcpy(address.sun_path, path.c_str(), path.size());

  int result = 0;
  do {
    result = connect(fd, reinterpret_cast<sockaddr*>(&address), sizeof(address));
  } while (result < 0 && errno == EINTR);

  if (result < 0 && errno == EINPROGRESS) {
    if (!waitForWritable(fd, timeout_ms)) {
      close(fd);
      return -1;
    }
    int socket_error = 0;
    socklen_t error_length = sizeof(socket_error);
    if (getsockopt(fd, SOL_SOCKET, SO_ERROR, &socket_error, &error_length) < 0 ||
        socket_error != 0) {
      close(fd);
      return -1;
    }
    result = 0;
  }

  if (result < 0) {
    close(fd);
    return -1;
  }
  return fd;
}

} // namespace obar
