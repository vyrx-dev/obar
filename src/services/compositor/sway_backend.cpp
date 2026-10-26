#include "services/compositor/sway_backend.h"

#include <fcntl.h>
#include <poll.h>
#include <sys/socket.h>
#include <sys/timerfd.h>
#include <sys/un.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <unordered_map>
#include <utility>

#include "services/compositor/sway_workspace_parser.h"

namespace obar {

namespace {

constexpr std::uint32_t kIpcGetWorkspaces = 1;
constexpr std::uint32_t kIpcSubscribe = 2;
constexpr std::uint32_t kIpcGetTree = 4;
constexpr std::uint32_t kEventWorkspace = 0x80000000U;
constexpr std::uint32_t kEventWindow = 0x80000003U;

constexpr std::size_t kIpcHeaderSize = 14;
constexpr std::size_t kMaxMessageBytes = 16U * 1024U * 1024U;
constexpr int kIpcTimeoutMs = 100;
constexpr int kMaxBackoffMs = 30000;

void writeU32(char* destination, std::uint32_t value) {
  destination[0] = static_cast<char>(value & 0xffU);
  destination[1] = static_cast<char>((value >> 8U) & 0xffU);
  destination[2] = static_cast<char>((value >> 16U) & 0xffU);
  destination[3] = static_cast<char>((value >> 24U) & 0xffU);
}

std::uint32_t readU32(const char* source) {
  return static_cast<std::uint32_t>(static_cast<unsigned char>(source[0])) |
         (static_cast<std::uint32_t>(static_cast<unsigned char>(source[1])) << 8U) |
         (static_cast<std::uint32_t>(static_cast<unsigned char>(source[2])) << 16U) |
         (static_cast<std::uint32_t>(static_cast<unsigned char>(source[3])) << 24U);
}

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

  refresh();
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

int SwayBackend::pollFd() const {
  if (!enabled_) {
    return -1;
  }
  return connected_ ? event_fd_ : retry_fd_;
}

short SwayBackend::pollEvents() const {
  return POLLIN;
}

void SwayBackend::dispatch(short revents) {
  if (!enabled_) {
    return;
  }

  if (!connected_) {
    if ((revents & POLLIN) != 0 && retry_fd_ >= 0) {
      std::uint64_t expirations = 0;
      while (read(retry_fd_, &expirations, sizeof(expirations)) < 0 && errno == EINTR) {
      }
      if (connectAndSubscribe()) {
        refresh();
      } else {
        scheduleReconnect();
      }
    }
    return;
  }

  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    handleDisconnect("event socket closed");
    return;
  }

  if ((revents & POLLIN) != 0) {
    if (!readEvents()) {
      return;
    }
  }

  if (refresh_pending_) {
    refresh_pending_ = false;
    refresh();
  }
}

bool SwayBackend::connectAndSubscribe() {
  closeSockets();

  const int command_fd = connectSocket(socket_path_);
  if (command_fd < 0) {
    return false;
  }

  const int event_fd = connectSocket(socket_path_);
  if (event_fd < 0) {
    close(command_fd);
    return false;
  }

  command_fd_ = command_fd;
  event_fd_ = event_fd;

  if (!subscribe()) {
    closeSockets();
    return false;
  }

  connected_ = true;
  backoff_ms_ = 1000;
  if (retry_fd_ >= 0) {
    itimerspec timer{};
    timerfd_settime(retry_fd_, 0, &timer, nullptr);
  }
  return true;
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
  event_buffer_.clear();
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

bool SwayBackend::refresh() {
  if (!connected_) {
    return false;
  }

  std::string workspaces_json;
  if (!request(command_fd_, kIpcGetWorkspaces, {}, workspaces_json)) {
    handleDisconnect("GET_WORKSPACES failed");
    return false;
  }

  std::string tree_json;
  if (!request(command_fd_, kIpcGetTree, {}, tree_json)) {
    handleDisconnect("GET_TREE failed");
    return false;
  }

  std::vector<Workspace> parsed;
  if (!parseSwayWorkspaces(workspaces_json, parsed)) {
    std::fprintf(stderr, "obar: [compositor/sway] malformed GET_WORKSPACES reply\n");
    return false;
  }

  std::unordered_map<std::string, std::uint32_t> window_counts;
  if (!parseSwayWindowCounts(tree_json, window_counts)) {
    std::fprintf(stderr, "obar: [compositor/sway] malformed GET_TREE reply\n");
  }
  for (Workspace& workspace : parsed) {
    const auto found = window_counts.find(workspace.name);
    workspace.window_count = found != window_counts.end() ? found->second : 0;
  }

  if (!sameWorkspaces(workspaces_, parsed)) {
    workspaces_ = std::move(parsed);
    if (callback_) {
      callback_();
    }
  }
  return true;
}

bool SwayBackend::readEvents() {
  for (;;) {
    char buffer[8192];
    const ssize_t bytes = read(event_fd_, buffer, sizeof(buffer));
    if (bytes > 0) {
      if (event_buffer_.size() + static_cast<std::size_t>(bytes) > kMaxMessageBytes) {
        handleDisconnect("event buffer overflow");
        return false;
      }
      event_buffer_.insert(event_buffer_.end(), buffer, buffer + bytes);
      continue;
    }
    if (bytes == 0) {
      handleDisconnect("event socket EOF");
      return false;
    }
    if (errno == EINTR) {
      continue;
    }
    if (errno == EAGAIN || errno == EWOULDBLOCK) {
      break;
    }
    handleDisconnect(std::strerror(errno));
    return false;
  }

  std::size_t offset = 0;
  while (event_buffer_.size() - offset >= kIpcHeaderSize) {
    const char* header = event_buffer_.data() + offset;
    if (std::memcmp(header, "i3-ipc", 6) != 0) {
      handleDisconnect("invalid event header");
      return false;
    }

    const std::uint32_t length = readU32(header + 6);
    if (length > kMaxMessageBytes) {
      handleDisconnect("oversized event");
      return false;
    }
    if (event_buffer_.size() - offset - kIpcHeaderSize < length) {
      break;
    }

    const std::uint32_t type = readU32(header + 10);
    if (type == kEventWorkspace || type == kEventWindow) {
      refresh_pending_ = true;
    }
    offset += kIpcHeaderSize + length;
  }

  if (offset > 0) {
    event_buffer_.erase(event_buffer_.begin(),
                        event_buffer_.begin() + static_cast<std::ptrdiff_t>(offset));
  }
  return true;
}

bool SwayBackend::subscribe() {
  std::string reply;
  if (!request(event_fd_, kIpcSubscribe, R"(["workspace","window"])", reply)) {
    std::fprintf(stderr, "obar: [compositor/sway] SUBSCRIBE request failed\n");
    return false;
  }
  if (!parseSwaySuccess(reply)) {
    std::fprintf(stderr, "obar: [compositor/sway] SUBSCRIBE was rejected\n");
    return false;
  }
  return true;
}

bool SwayBackend::request(int fd, std::uint32_t type, std::string_view payload,
                          std::string& reply) {
  if (fd < 0) {
    return false;
  }

  char header[kIpcHeaderSize];
  std::memcpy(header, "i3-ipc", 6);
  writeU32(header + 6, static_cast<std::uint32_t>(payload.size()));
  writeU32(header + 10, type);

  if (!writeExact(fd, header, sizeof(header))) {
    return false;
  }
  if (!payload.empty() && !writeExact(fd, payload.data(), payload.size())) {
    return false;
  }
  return readMessage(fd, reply);
}

bool SwayBackend::readMessage(int fd, std::string& payload) {
  char header[kIpcHeaderSize];
  if (!readExact(fd, header, sizeof(header))) {
    return false;
  }
  if (std::memcmp(header, "i3-ipc", 6) != 0) {
    return false;
  }

  const std::uint32_t length = readU32(header + 6);
  if (length > kMaxMessageBytes) {
    return false;
  }

  payload.resize(length);
  if (length == 0) {
    return true;
  }
  return readExact(fd, payload.data(), length);
}

bool SwayBackend::readExact(int fd, void* data, std::size_t length) {
  auto* bytes = static_cast<char*>(data);
  std::size_t offset = 0;
  const auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(kIpcTimeoutMs);

  while (offset < length) {
    const ssize_t result = read(fd, bytes + offset, length - offset);
    if (result > 0) {
      offset += static_cast<std::size_t>(result);
      continue;
    }
    if (result == 0) {
      return false;
    }
    if (errno == EINTR) {
      continue;
    }
    if (errno != EAGAIN && errno != EWOULDBLOCK) {
      return false;
    }

    const auto now = std::chrono::steady_clock::now();
    if (now >= deadline) {
      return false;
    }
    const auto remaining =
        std::chrono::duration_cast<std::chrono::milliseconds>(deadline - now).count();
    pollfd descriptor{.fd = fd, .events = POLLIN, .revents = 0};
    int ready = 0;
    do {
      ready = poll(&descriptor, 1, static_cast<int>(remaining));
    } while (ready < 0 && errno == EINTR);
    if (ready <= 0) {
      return false;
    }
  }
  return true;
}

bool SwayBackend::writeExact(int fd, const void* data, std::size_t length) {
  const auto* bytes = static_cast<const char*>(data);
  std::size_t offset = 0;
  const auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(kIpcTimeoutMs);

  while (offset < length) {
    const ssize_t result = write(fd, bytes + offset, length - offset);
    if (result > 0) {
      offset += static_cast<std::size_t>(result);
      continue;
    }
    if (result < 0 && errno == EINTR) {
      continue;
    }
    if (result < 0 && errno != EAGAIN && errno != EWOULDBLOCK) {
      return false;
    }

    const auto now = std::chrono::steady_clock::now();
    if (now >= deadline) {
      return false;
    }
    const auto remaining =
        std::chrono::duration_cast<std::chrono::milliseconds>(deadline - now).count();
    pollfd descriptor{.fd = fd, .events = POLLOUT, .revents = 0};
    int ready = 0;
    do {
      ready = poll(&descriptor, 1, static_cast<int>(remaining));
    } while (ready < 0 && errno == EINTR);
    if (ready <= 0) {
      return false;
    }
  }
  return true;
}

bool SwayBackend::waitFor(int fd, short events) {
  pollfd descriptor{.fd = fd, .events = events, .revents = 0};
  int ready = 0;
  do {
    ready = poll(&descriptor, 1, kIpcTimeoutMs);
  } while (ready < 0 && errno == EINTR);
  return ready > 0 && (descriptor.revents & events) != 0;
}

int SwayBackend::connectSocket(const std::string& path) {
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

  int result = connect(fd, reinterpret_cast<sockaddr*>(&address), sizeof(address));
  if (result < 0 && errno == EINPROGRESS) {
    if (!waitFor(fd, POLLOUT)) {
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
