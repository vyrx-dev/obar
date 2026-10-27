#include "services/compositor/niri_backend.h"

#include <fcntl.h>
#include <poll.h>
#include <sys/socket.h>
#include <sys/timerfd.h>
#include <sys/un.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string_view>
#include <utility>

#include "services/compositor/niri_ipc.h"

namespace obar {

namespace {

constexpr int kConnectTimeoutMs = 50;
constexpr int kMaxBackoffMs = 30000;
constexpr std::size_t kMaxLineBytes = 4U * 1024U * 1024U;

} // namespace

NiriBackend::~NiriBackend() {
  shutdown();
}

bool NiriBackend::initialize(ChangeCallback callback) {
  callback_ = std::move(callback);
  if (enabled_) {
    return true;
  }

  const char* path = std::getenv("NIRI_SOCKET");
  if (path == nullptr || *path == '\0') {
    std::fprintf(stderr, "obar: [compositor/niri] NIRI_SOCKET is not set; workspaces disabled\n");
    enabled_ = false;
    return true;
  }

  state_.reset();
  enabled_ = true;
  backoff_ms_ = 1000;
  retry_fd_ = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
  if (retry_fd_ < 0) {
    std::fprintf(stderr, "obar: [compositor/niri] timerfd_create failed: %s; workspaces disabled\n",
                 std::strerror(errno));
    enabled_ = false;
    return true;
  }

  if (!connectAndSubscribe()) {
    std::fprintf(
        stderr, "obar: [compositor/niri] cannot connect to %s; retrying in the background\n", path);
    scheduleReconnect();
  }
  return true;
}

void NiriBackend::shutdown() {
  enabled_ = false;
  closeSockets();
  if (retry_fd_ >= 0) {
    close(retry_fd_);
    retry_fd_ = -1;
  }
}

std::size_t NiriBackend::pollSourceCount() const {
  if (!enabled_) {
    return 0;
  }
  return connected_ ? 2 : 1;
}

int NiriBackend::pollFd(std::size_t index) const {
  if (!enabled_) {
    return -1;
  }
  if (!connected_) {
    return index == 0 ? retry_fd_ : -1;
  }
  if (index == 0) {
    return event_fd_;
  }
  return index == 1 ? action_fd_ : -1;
}

short NiriBackend::pollEvents(std::size_t index) const {
  if (!enabled_) {
    return 0;
  }
  if (!connected_) {
    return POLLIN;
  }
  const std::vector<char>& writes = index == 0 ? event_write_buffer_ : action_write_buffer_;
  short events = POLLIN;
  if (!writes.empty()) {
    events |= POLLOUT;
  }
  return events;
}

void NiriBackend::dispatch(std::size_t index, short revents) {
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
    dispatchEvent(revents);
  } else if (index == 1) {
    dispatchAction(revents);
  }

  pumpActions();
}

void NiriBackend::dispatchEvent(short revents) {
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
    processEventLines();
  }
}

void NiriBackend::dispatchAction(short revents) {
  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    handleDisconnect("action socket closed");
    return;
  }
  if ((revents & POLLOUT) != 0 && !flushWrites(action_fd_, action_write_buffer_)) {
    handleDisconnect("action write failed");
    return;
  }
  if ((revents & POLLIN) != 0) {
    if (!readAvailable(action_fd_, action_read_buffer_)) {
      handleDisconnect("action read failed");
      return;
    }
    processActionLines();
  }
}

bool NiriBackend::connectAndSubscribe() {
  closeSockets();

  const char* path = std::getenv("NIRI_SOCKET");
  if (path == nullptr || *path == '\0') {
    return false;
  }
  const std::string socket_path = path;

  const int event_fd = connectSocket(socket_path, kConnectTimeoutMs);
  if (event_fd < 0) {
    return false;
  }
  const int action_fd = connectSocket(socket_path, kConnectTimeoutMs);
  if (action_fd < 0) {
    close(event_fd);
    return false;
  }

  event_fd_ = event_fd;
  action_fd_ = action_fd;
  connected_ = true;
  backoff_ms_ = 1000;

  event_read_buffer_.clear();
  event_write_buffer_.clear();
  action_read_buffer_.clear();
  action_write_buffer_.clear();
  action_queue_.clear();
  action_outstanding_ = false;
  outstanding_coalescible_ = false;
  coalescible_pending_ = false;

  if (retry_fd_ >= 0) {
    itimerspec timer{};
    timerfd_settime(retry_fd_, 0, &timer, nullptr);
  }

  constexpr std::string_view kEventStreamRequest = "\"EventStream\"\n";
  event_write_buffer_.assign(kEventStreamRequest.begin(), kEventStreamRequest.end());
  if (!flushWrites(event_fd_, event_write_buffer_)) {
    closeSockets();
    return false;
  }
  return true;
}

void NiriBackend::closeSockets() {
  if (event_fd_ >= 0) {
    close(event_fd_);
    event_fd_ = -1;
  }
  if (action_fd_ >= 0) {
    close(action_fd_);
    action_fd_ = -1;
  }
  connected_ = false;
  event_read_buffer_.clear();
  event_write_buffer_.clear();
  action_read_buffer_.clear();
  action_write_buffer_.clear();
  action_queue_.clear();
  action_outstanding_ = false;
  outstanding_coalescible_ = false;
  coalescible_pending_ = false;
}

void NiriBackend::scheduleReconnect() {
  if (retry_fd_ < 0) {
    return;
  }

  itimerspec timer{};
  timer.it_value.tv_sec = backoff_ms_ / 1000;
  timer.it_value.tv_nsec = static_cast<long>(backoff_ms_ % 1000) * 1000000L;
  timerfd_settime(retry_fd_, 0, &timer, nullptr);
  backoff_ms_ = std::min(backoff_ms_ * 2, kMaxBackoffMs);
}

void NiriBackend::handleDisconnect(const char* reason) {
  if (connected_) {
    std::fprintf(stderr, "obar: [compositor/niri] disconnected: %s\n", reason);
  }
  closeSockets();
  if (enabled_) {
    scheduleReconnect();
  }
}

void NiriBackend::processEventLines() {
  std::size_t start = 0;
  for (;;) {
    const auto newline = std::find(event_read_buffer_.begin() + static_cast<std::ptrdiff_t>(start),
                                   event_read_buffer_.end(), '\n');
    if (newline == event_read_buffer_.end()) {
      break;
    }
    const std::size_t end =
        static_cast<std::size_t>(std::distance(event_read_buffer_.begin(), newline));
    std::string_view line(event_read_buffer_.data() + start, end - start);
    start = end + 1;
    if (!line.empty() && line.back() == '\r') {
      line.remove_suffix(1);
    }
    if (line.empty()) {
      continue;
    }

    bool changed = false;
    if (!state_.applyEvent(line, changed)) {
      std::fprintf(stderr, "obar: [compositor/niri] skipping malformed event line\n");
      continue;
    }
    if (changed && callback_) {
      callback_();
    }
  }

  if (start > 0) {
    event_read_buffer_.erase(event_read_buffer_.begin(),
                             event_read_buffer_.begin() + static_cast<std::ptrdiff_t>(start));
  }
}

void NiriBackend::processActionLines() {
  std::size_t start = 0;
  for (;;) {
    const auto newline = std::find(action_read_buffer_.begin() + static_cast<std::ptrdiff_t>(start),
                                   action_read_buffer_.end(), '\n');
    if (newline == action_read_buffer_.end()) {
      break;
    }
    const std::size_t end =
        static_cast<std::size_t>(std::distance(action_read_buffer_.begin(), newline));
    std::string_view line(action_read_buffer_.data() + start, end - start);
    start = end + 1;
    if (!line.empty() && line.back() == '\r') {
      line.remove_suffix(1);
    }
    if (line.empty()) {
      continue;
    }

    std::string error;
    const NiriReply reply = parseNiriReply(line, error);
    if (reply == NiriReply::Invalid) {
      std::fprintf(stderr, "obar: [compositor/niri] malformed action reply; reconnecting\n");
      handleDisconnect("malformed action reply");
      return;
    }
    if (reply == NiriReply::Err) {
      std::fprintf(stderr, "obar: [compositor/niri] action failed: %s\n", error.c_str());
    }
    action_outstanding_ = false;
    if (outstanding_coalescible_) {
      coalescible_pending_ = false;
    }
    outstanding_coalescible_ = false;
  }

  if (start > 0) {
    action_read_buffer_.erase(action_read_buffer_.begin(),
                              action_read_buffer_.begin() + static_cast<std::ptrdiff_t>(start));
  }
}

void NiriBackend::enqueueAction(std::string payload, bool coalescible) {
  action_queue_.push_back(Action{std::move(payload), coalescible});
  pumpActions();
}

void NiriBackend::pumpActions() {
  if (!connected_ || action_fd_ < 0) {
    return;
  }
  if (!action_write_buffer_.empty()) {
    if (!flushWrites(action_fd_, action_write_buffer_)) {
      handleDisconnect("action write failed");
    }
    if (!connected_ || !action_write_buffer_.empty()) {
      return;
    }
  }
  if (action_outstanding_ || action_queue_.empty()) {
    return;
  }

  Action action = std::move(action_queue_.front());
  action_queue_.pop_front();
  action_outstanding_ = true;
  outstanding_coalescible_ = action.coalescible;
  action_write_buffer_.insert(action_write_buffer_.end(), action.payload.begin(),
                              action.payload.end());
  if (!flushWrites(action_fd_, action_write_buffer_)) {
    handleDisconnect("action write failed");
  }
}

bool NiriBackend::activateWorkspace(const Workspace& workspace) {
  if (!enabled_ || !connected_) {
    return false;
  }
  enqueueAction(niriFocusWorkspaceRequest(workspace.id), false);
  return connected_;
}

bool NiriBackend::focusAdjacentWorkspace(bool forward) {
  if (!enabled_ || !connected_) {
    return false;
  }
  if (coalescible_pending_) {
    return false;
  }
  coalescible_pending_ = true;
  enqueueAction(forward ? niriFocusUpRequest() : niriFocusDownRequest(), true);
  return connected_;
}

bool NiriBackend::flushWrites(int fd, std::vector<char>& buffer) {
  while (!buffer.empty()) {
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

bool NiriBackend::readAvailable(int fd, std::vector<char>& buffer) {
  for (;;) {
    char chunk[8192];
    const ssize_t bytes = recv(fd, chunk, sizeof(chunk), 0);
    if (bytes > 0) {
      const std::size_t received = static_cast<std::size_t>(bytes);
      if (buffer.size() + received > kMaxLineBytes) {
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

bool NiriBackend::waitForWritable(int fd, int timeout_ms) {
  pollfd descriptor{.fd = fd, .events = POLLOUT, .revents = 0};
  int ready = 0;
  do {
    ready = poll(&descriptor, 1, timeout_ms);
  } while (ready < 0 && errno == EINTR);
  return ready > 0 && (descriptor.revents & POLLOUT) != 0;
}

int NiriBackend::connectSocket(const std::string& path, int timeout_ms) {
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
