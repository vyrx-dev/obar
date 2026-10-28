#include "services/mpris/mpris_service.h"

#include <poll.h>
#include <sys/timerfd.h>
#include <systemd/sd-bus.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <limits>
#include <optional>
#include <string_view>
#include <utility>
#include <vector>

namespace obar {

namespace {

constexpr const char* kDbusService = "org.freedesktop.DBus";
constexpr const char* kDbusPath = "/org/freedesktop/DBus";
constexpr const char* kDbusInterface = "org.freedesktop.DBus";
constexpr const char* kMprisPrefix = "org.mpris.MediaPlayer2.";
constexpr const char* kMprisPath = "/org/mpris/MediaPlayer2";
constexpr const char* kMprisRootInterface = "org.mpris.MediaPlayer2";
constexpr const char* kMprisPlayerInterface = "org.mpris.MediaPlayer2.Player";
constexpr const char* kPropertiesInterface = "org.freedesktop.DBus.Properties";
constexpr const char* kNameOwnerRule =
    "type='signal',sender='org.freedesktop.DBus',interface='org.freedesktop.DBus',"
    "member='NameOwnerChanged'";
constexpr const char* kPropertiesRule =
    "type='signal',interface='org.freedesktop.DBus.Properties',member='PropertiesChanged',"
    "path='/org/mpris/MediaPlayer2'";

constexpr int kDefaultFallbackSeconds = 5;
constexpr std::uint64_t kMethodTimeoutUsec = 2 * 1000 * 1000;

bool isMprisName(const char* name) {
  return name != nullptr && std::string_view(name).starts_with(kMprisPrefix);
}

PlaybackStatus decodePlaybackStatus(const char* value) {
  if (value == nullptr) {
    return PlaybackStatus::Unknown;
  }
  if (std::strcmp(value, "Playing") == 0) {
    return PlaybackStatus::Playing;
  }
  if (std::strcmp(value, "Paused") == 0) {
    return PlaybackStatus::Paused;
  }
  if (std::strcmp(value, "Stopped") == 0) {
    return PlaybackStatus::Stopped;
  }
  return PlaybackStatus::Unknown;
}

bool readStringVariant(sd_bus_message* message, std::string& output) {
  const char* value = nullptr;
  if (sd_bus_message_read(message, "v", "s", &value) < 0) {
    return false;
  }
  output = value != nullptr ? value : "";
  return true;
}

bool readStringArrayVariant(sd_bus_message* message, std::string& output) {
  if (sd_bus_message_enter_container(message, SD_BUS_TYPE_VARIANT, "as") <= 0) {
    return false;
  }
  if (sd_bus_message_enter_container(message, SD_BUS_TYPE_ARRAY, "s") <= 0) {
    sd_bus_message_exit_container(message);
    return false;
  }

  std::string joined;
  for (;;) {
    const char* value = nullptr;
    const int result = sd_bus_message_read(message, "s", &value);
    if (result < 0) {
      sd_bus_message_exit_container(message);
      sd_bus_message_exit_container(message);
      return false;
    }
    if (result == 0) {
      break;
    }
    if (value == nullptr || *value == '\0') {
      continue;
    }
    if (!joined.empty()) {
      joined += ", ";
    }
    joined += value;
  }

  if (sd_bus_message_exit_container(message) < 0 || sd_bus_message_exit_container(message) < 0) {
    return false;
  }
  output = std::move(joined);
  return true;
}

bool readLengthVariant(sd_bus_message* message, const char* contents, std::int64_t& output) {
  if (contents == nullptr) {
    return false;
  }

  if (std::strcmp(contents, "x") == 0) {
    std::int64_t value = 0;
    if (sd_bus_message_read(message, "v", "x", &value) < 0) {
      return false;
    }
    output = value;
    return true;
  }
  if (std::strcmp(contents, "t") == 0) {
    std::uint64_t value = 0;
    if (sd_bus_message_read(message, "v", "t", &value) < 0) {
      return false;
    }
    output = value > static_cast<std::uint64_t>(std::numeric_limits<std::int64_t>::max())
                 ? std::numeric_limits<std::int64_t>::max()
                 : static_cast<std::int64_t>(value);
    return true;
  }
  if (std::strcmp(contents, "i") == 0) {
    std::int32_t value = 0;
    if (sd_bus_message_read(message, "v", "i", &value) < 0) {
      return false;
    }
    output = value;
    return true;
  }
  if (std::strcmp(contents, "u") == 0) {
    std::uint32_t value = 0;
    if (sd_bus_message_read(message, "v", "u", &value) < 0) {
      return false;
    }
    output = value;
    return true;
  }

  if (sd_bus_message_skip(message, "v") < 0) {
    return false;
  }
  return false;
}

} // namespace

MprisService::~MprisService() {
  shutdown();
}

bool MprisService::initialize(ChangeCallback callback, int fallback_seconds) {
  shutdown();
  callback_ = std::move(callback);
  fallback_seconds_ = fallback_seconds > 0 ? fallback_seconds : kDefaultFallbackSeconds;

  timer_fd_ = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
  if (timer_fd_ < 0) {
    std::fprintf(stderr, "obar: [service/mpris] timerfd_create failed: %s\n", std::strerror(errno));
    return false;
  }

  itimerspec timer{};
  timer.it_value.tv_sec = fallback_seconds_;
  timer.it_interval.tv_sec = fallback_seconds_;
  if (timerfd_settime(timer_fd_, 0, &timer, nullptr) < 0) {
    std::fprintf(stderr, "obar: [service/mpris] timerfd_settime failed: %s\n",
                 std::strerror(errno));
    close(timer_fd_);
    timer_fd_ = -1;
    return false;
  }

  // A missing session bus is not fatal: the fallback timer keeps retrying, and
  // the widget renders nothing while no player is available.
  if (openBus()) {
    discoverPlayers();
  }
  return true;
}

void MprisService::shutdown() {
  if (name_owner_slot_ != nullptr) {
    sd_bus_slot_unref(name_owner_slot_);
    name_owner_slot_ = nullptr;
  }
  if (properties_slot_ != nullptr) {
    sd_bus_slot_unref(properties_slot_);
    properties_slot_ = nullptr;
  }
  if (bus_ != nullptr) {
    sd_bus_flush_close_unref(bus_);
    bus_ = nullptr;
  }
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }
  players_.clear();
  known_names_.clear();
  owner_names_.clear();
  query_queue_.clear();
  current_query_.reset();
  query_stage_ = QueryStage::PlayerProperties;
  list_names_in_flight_ = false;
  list_names_pending_ = false;
  requery_current_ = false;
  snapshot_ = {};
  callback_ = nullptr;
}

std::size_t MprisService::pollSourceCount() const {
  std::size_t count = timer_fd_ >= 0 ? 1 : 0;
  count += bus_ != nullptr ? 1 : 0;
  return count;
}

int MprisService::pollFd(std::size_t index) const {
  if (timer_fd_ >= 0) {
    if (index == 0) {
      return timer_fd_;
    }
    --index;
  }
  if (index == 0 && bus_ != nullptr) {
    return sd_bus_get_fd(bus_);
  }
  return -1;
}

short MprisService::pollEvents(std::size_t index) const {
  if (timer_fd_ >= 0) {
    if (index == 0) {
      return POLLIN;
    }
    --index;
  }
  if (index == 0 && bus_ != nullptr) {
    return static_cast<short>(sd_bus_get_events(bus_));
  }
  return 0;
}

void MprisService::dispatch(std::size_t index, short revents) {
  const bool has_timer = timer_fd_ >= 0;
  if (has_timer && index == 0) {
    if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
      std::fprintf(stderr,
                   "obar: [service/mpris] timer fd failed (revents=0x%x); refresh disabled\n",
                   static_cast<unsigned>(revents));
      close(timer_fd_);
      timer_fd_ = -1;
      return;
    }
    if ((revents & POLLIN) == 0) {
      return;
    }

    std::uint64_t expirations = 0;
    while (read(timer_fd_, &expirations, sizeof(expirations)) < 0 && errno == EINTR) {
    }
    discoverPlayers();
    return;
  }

  const std::size_t bus_index = has_timer ? 1 : 0;
  if (index != bus_index || bus_ == nullptr) {
    return;
  }

  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    std::fprintf(stderr,
                 "obar: [service/mpris] session bus connection failed (revents=0x%x); "
                 "reconnecting\n",
                 static_cast<unsigned>(revents));
    resetBus();
    if (openBus()) {
      discoverPlayers();
    }
    return;
  }
  if ((revents & POLLIN) == 0) {
    return;
  }

  for (;;) {
    const int result = sd_bus_process(bus_, nullptr);
    if (result < 0) {
      std::fprintf(stderr, "obar: [service/mpris] sd_bus_process failed: %s\n",
                   std::strerror(-result));
      resetBus();
      if (openBus()) {
        discoverPlayers();
      }
      return;
    }
    if (result == 0) {
      break;
    }
  }
  sd_bus_flush(bus_);
}

bool MprisService::openBus() {
  if (bus_ != nullptr) {
    return true;
  }

  sd_bus* bus = nullptr;
  const int result = sd_bus_open_user(&bus);
  if (result < 0) {
    logFailureOnce("cannot connect to the session bus; media shows nothing");
    return false;
  }
  bus_ = bus;

  const int timeout_result = sd_bus_set_method_call_timeout(bus_, kMethodTimeoutUsec);
  if (timeout_result < 0) {
    std::fprintf(stderr, "obar: [service/mpris] sd_bus_set_method_call_timeout failed: %s\n",
                 std::strerror(-timeout_result));
  }

  const int owner_result = sd_bus_add_match(bus_, &name_owner_slot_, kNameOwnerRule,
                                            &MprisService::onNameOwnerChanged, this);
  if (owner_result < 0) {
    name_owner_slot_ = nullptr;
    std::fprintf(stderr, "obar: [service/mpris] NameOwnerChanged match failed: %s\n",
                 std::strerror(-owner_result));
  }

  const int properties_result = sd_bus_add_match(bus_, &properties_slot_, kPropertiesRule,
                                                 &MprisService::onPropertiesChanged, this);
  if (properties_result < 0) {
    properties_slot_ = nullptr;
    std::fprintf(stderr, "obar: [service/mpris] PropertiesChanged match failed: %s\n",
                 std::strerror(-properties_result));
  }

  sd_bus_flush(bus_);
  for (;;) {
    const int processed = sd_bus_process(bus_, nullptr);
    if (processed <= 0) {
      break;
    }
  }
  failure_logged_ = false;
  return true;
}

void MprisService::resetBus() {
  if (name_owner_slot_ != nullptr) {
    sd_bus_slot_unref(name_owner_slot_);
    name_owner_slot_ = nullptr;
  }
  if (properties_slot_ != nullptr) {
    sd_bus_slot_unref(properties_slot_);
    properties_slot_ = nullptr;
  }
  if (bus_ != nullptr) {
    sd_bus_flush_close_unref(bus_);
    bus_ = nullptr;
  }
  players_.clear();
  known_names_.clear();
  owner_names_.clear();
  query_queue_.clear();
  current_query_.reset();
  query_stage_ = QueryStage::PlayerProperties;
  list_names_in_flight_ = false;
  list_names_pending_ = false;
  requery_current_ = false;
  publishSnapshot();
}

void MprisService::discoverPlayers() {
  if (list_names_in_flight_) {
    list_names_pending_ = true;
    return;
  }
  if (bus_ == nullptr && !openBus()) {
    return;
  }

  list_names_in_flight_ = true;
  const int result =
      sd_bus_call_method_async(bus_, nullptr, kDbusService, kDbusPath, kDbusInterface, "ListNames",
                               &MprisService::onListNamesReply, this, nullptr);
  if (result < 0) {
    list_names_in_flight_ = false;
    std::fprintf(stderr, "obar: [service/mpris] failed to queue ListNames: %s\n",
                 std::strerror(-result));
    resetBus();
    return;
  }
  sd_bus_flush(bus_);
}

void MprisService::enqueuePlayerQuery(const std::string& bus_name) {
  if (!known_names_.contains(bus_name)) {
    return;
  }
  if (current_query_ && *current_query_ == bus_name) {
    requery_current_ = true;
    return;
  }
  if (std::find(query_queue_.begin(), query_queue_.end(), bus_name) != query_queue_.end()) {
    return;
  }
  query_queue_.push_back(bus_name);
  startNextPlayerQuery();
}

void MprisService::removePlayer(const std::string& bus_name) {
  known_names_.erase(bus_name);
  for (auto iterator = owner_names_.begin(); iterator != owner_names_.end();) {
    if (iterator->second == bus_name) {
      iterator = owner_names_.erase(iterator);
    } else {
      ++iterator;
    }
  }
  query_queue_.erase(std::remove(query_queue_.begin(), query_queue_.end(), bus_name),
                     query_queue_.end());
  const bool removed = players_.erase(bus_name) > 0;
  if (current_query_ && *current_query_ == bus_name) {
    requery_current_ = false;
  }
  if (removed) {
    publishSnapshot();
  }
}

void MprisService::applyPlayer(const std::string& bus_name, const MprisPlayer& player) {
  if (!known_names_.contains(bus_name)) {
    return;
  }
  MprisPlayer next = player;
  next.bus_name = bus_name;
  if (next.identity.empty()) {
    next.identity = bus_name;
  }
  players_[bus_name] = std::move(next);
  publishSnapshot();
}

void MprisService::startNextPlayerQuery() {
  if (bus_ == nullptr || current_query_) {
    return;
  }

  while (!current_query_ && !query_queue_.empty()) {
    std::string bus_name = std::move(query_queue_.front());
    query_queue_.pop_front();
    if (!known_names_.contains(bus_name)) {
      continue;
    }
    current_query_ = std::move(bus_name);
    query_stage_ = QueryStage::PlayerProperties;
    requery_current_ = false;
    if (!requestCurrentQuery()) {
      current_query_.reset();
      query_stage_ = QueryStage::PlayerProperties;
    }
  }
}

bool MprisService::requestCurrentQuery() {
  if (bus_ == nullptr || !current_query_) {
    return false;
  }

  const bool root = query_stage_ == QueryStage::RootProperties;
  const char* interface = root ? kMprisRootInterface : kMprisPlayerInterface;
  const int result = sd_bus_call_method_async(bus_, nullptr, current_query_->c_str(), kMprisPath,
                                              kPropertiesInterface, "GetAll",
                                              &MprisService::onGetAllReply, this, "s", interface);
  if (result < 0) {
    std::fprintf(stderr, "obar: [service/mpris] failed to queue GetAll: %s\n",
                 std::strerror(-result));
    return false;
  }
  sd_bus_flush(bus_);
  return true;
}

void MprisService::finishCurrentQuery() {
  const std::optional<std::string> finished = current_query_;
  current_query_.reset();
  query_stage_ = QueryStage::PlayerProperties;

  if (requery_current_) {
    requery_current_ = false;
    if (finished && known_names_.contains(*finished)) {
      query_queue_.push_front(*finished);
    }
  }
  startNextPlayerQuery();
}

void MprisService::publishSnapshot() {
  std::vector<MprisPlayer> players;
  players.reserve(players_.size());
  for (const auto& [bus_name, player] : players_) {
    (void)bus_name;
    players.push_back(player);
  }

  MediaSnapshot next;
  if (const std::optional<MprisPlayer> selected = selectMediaPlayer(players)) {
    next = mediaSnapshotFromPlayer(*selected);
  }
  if (next == snapshot_) {
    return;
  }
  snapshot_ = std::move(next);
  if (callback_) {
    callback_();
  }
}

void MprisService::logFailureOnce(const char* message) {
  if (failure_logged_) {
    return;
  }
  std::fprintf(stderr, "obar: [service/mpris] %s\n", message);
  failure_logged_ = true;
}

int MprisService::onNameOwnerChanged(sd_bus_message* message, void* userdata, sd_bus_error* error) {
  (void)error;
  auto* service = static_cast<MprisService*>(userdata);
  if (service == nullptr || message == nullptr) {
    return 0;
  }

  const char* name = nullptr;
  const char* old_owner = nullptr;
  const char* new_owner = nullptr;
  if (sd_bus_message_read(message, "sss", &name, &old_owner, &new_owner) < 0) {
    return 0;
  }
  if (!isMprisName(name)) {
    return 0;
  }

  if (old_owner != nullptr && *old_owner != '\0') {
    const auto owner = service->owner_names_.find(old_owner);
    if (owner != service->owner_names_.end() && owner->second == name) {
      service->owner_names_.erase(owner);
    }
  }

  if (new_owner == nullptr || *new_owner == '\0') {
    service->removePlayer(name);
    return 0;
  }
  service->owner_names_[new_owner] = name;
  service->known_names_[name] = true;
  service->enqueuePlayerQuery(name);
  return 0;
}

int MprisService::onPropertiesChanged(sd_bus_message* message, void* userdata,
                                      sd_bus_error* error) {
  (void)error;
  auto* service = static_cast<MprisService*>(userdata);
  if (service == nullptr || message == nullptr) {
    return 0;
  }

  const char* interface = nullptr;
  if (sd_bus_message_read(message, "s", &interface) <= 0 || interface == nullptr) {
    return 0;
  }
  if (std::strcmp(interface, kMprisRootInterface) != 0 &&
      std::strcmp(interface, kMprisPlayerInterface) != 0) {
    return 0;
  }

  // Signal senders are unique names such as :1.42, not the well-known
  // org.mpris.MediaPlayer2.* name. Resolve through the owner map populated by
  // NameOwnerChanged, falling back to refreshing every known player when the
  // map is incomplete (for example, when the bar started after the player).
  const char* sender = sd_bus_message_get_sender(message);
  if (sender != nullptr) {
    if (isMprisName(sender)) {
      service->known_names_[sender] = true;
      service->enqueuePlayerQuery(sender);
      return 0;
    }
    const auto owner = service->owner_names_.find(sender);
    if (owner != service->owner_names_.end()) {
      service->known_names_[owner->second] = true;
      service->enqueuePlayerQuery(owner->second);
      return 0;
    }
  }

  for (const auto& [name, present] : service->known_names_) {
    (void)present;
    service->enqueuePlayerQuery(name);
  }
  return 0;
}

int MprisService::onListNamesReply(sd_bus_message* message, void* userdata, sd_bus_error* error) {
  auto* service = static_cast<MprisService*>(userdata);
  if (service == nullptr) {
    return 0;
  }

  service->list_names_in_flight_ = false;

  bool failed = (error != nullptr && sd_bus_error_is_set(error)) ||
                (message != nullptr && sd_bus_message_is_method_error(message, nullptr) > 0);
  if (failed || message == nullptr) {
    service->logFailureOnce("cannot list session bus names; media refresh will retry");
  } else {
    std::map<std::string, bool> found;
    int result = sd_bus_message_enter_container(message, SD_BUS_TYPE_ARRAY, "s");
    if (result <= 0) {
      service->logFailureOnce("cannot parse the session bus name list; media refresh will retry");
    } else {
      for (;;) {
        const char* name = nullptr;
        result = sd_bus_message_read(message, "s", &name);
        if (result < 0) {
          service->logFailureOnce(
              "cannot parse the session bus name list; media refresh will retry");
          break;
        }
        if (result == 0) {
          break;
        }
        if (isMprisName(name)) {
          found[name] = true;
        }
      }
      if (sd_bus_message_exit_container(message) < 0) {
        failed = true;
      }
    }

    if (result >= 0 && !failed) {
      service->failure_logged_ = false;
      service->known_names_ = std::move(found);

      for (auto iterator = service->players_.begin(); iterator != service->players_.end();) {
        if (service->known_names_.contains(iterator->first)) {
          ++iterator;
        } else {
          iterator = service->players_.erase(iterator);
        }
      }
      service->publishSnapshot();

      for (const auto& [name, present] : service->known_names_) {
        (void)present;
        service->enqueuePlayerQuery(name);
      }
    }
  }

  if (service->list_names_pending_) {
    service->list_names_pending_ = false;
    service->discoverPlayers();
  }
  return 0;
}

int MprisService::onGetAllReply(sd_bus_message* message, void* userdata, sd_bus_error* error) {
  auto* service = static_cast<MprisService*>(userdata);
  if (service == nullptr || !service->current_query_) {
    return 0;
  }

  const std::string bus_name = *service->current_query_;
  const bool failed = (error != nullptr && sd_bus_error_is_set(error)) ||
                      (message != nullptr && sd_bus_message_is_method_error(message, nullptr) > 0);

  if (failed || message == nullptr) {
    if (service->query_stage_ == QueryStage::PlayerProperties) {
      service->removePlayer(bus_name);
    }
    service->finishCurrentQuery();
    return 0;
  }

  if (!service->known_names_.contains(bus_name)) {
    service->finishCurrentQuery();
    return 0;
  }

  if (service->query_stage_ == QueryStage::PlayerProperties) {
    MprisPlayer player;
    const auto existing = service->players_.find(bus_name);
    if (existing != service->players_.end()) {
      player = existing->second;
    }
    player.bus_name = bus_name;

    if (!parsePlayerProperties(message, player)) {
      service->removePlayer(bus_name);
      service->finishCurrentQuery();
      return 0;
    }

    if (player.identity.empty()) {
      player.identity = bus_name;
    }
    service->applyPlayer(bus_name, player);
    service->query_stage_ = QueryStage::RootProperties;
    if (!service->requestCurrentQuery()) {
      service->finishCurrentQuery();
    }
    return 0;
  }

  const auto existing = service->players_.find(bus_name);
  if (existing != service->players_.end()) {
    MprisPlayer player = existing->second;
    if (parseRootProperties(message, player) && !player.identity.empty()) {
      existing->second.identity = std::move(player.identity);
      service->publishSnapshot();
    }
  }
  service->finishCurrentQuery();
  return 0;
}

bool MprisService::parsePlayerProperties(sd_bus_message* message, MprisPlayer& player) {
  int result = sd_bus_message_enter_container(message, SD_BUS_TYPE_ARRAY, "{sv}");
  if (result <= 0) {
    return false;
  }

  for (;;) {
    result = sd_bus_message_enter_container(message, SD_BUS_TYPE_DICT_ENTRY, "sv");
    if (result < 0) {
      return false;
    }
    if (result == 0) {
      break;
    }

    const char* key = nullptr;
    result = sd_bus_message_read(message, "s", &key);
    if (result <= 0 || key == nullptr) {
      return false;
    }

    char type = 0;
    const char* contents = nullptr;
    result = sd_bus_message_peek_type(message, &type, &contents);
    if (result <= 0) {
      return false;
    }

    const std::string_view name(key);
    if (type != SD_BUS_TYPE_VARIANT) {
      if (sd_bus_message_skip(message, "v") < 0) {
        return false;
      }
    } else if (name == "PlaybackStatus" && contents != nullptr && std::strcmp(contents, "s") == 0) {
      const char* value = nullptr;
      if (sd_bus_message_read(message, "v", "s", &value) < 0) {
        return false;
      }
      player.status = decodePlaybackStatus(value);
    } else if (name == "Metadata" && contents != nullptr && std::strcmp(contents, "a{sv}") == 0) {
      if (sd_bus_message_enter_container(message, SD_BUS_TYPE_VARIANT, "a{sv}") <= 0) {
        return false;
      }
      if (!parseMetadata(message, player)) {
        return false;
      }
      if (sd_bus_message_exit_container(message) < 0) {
        return false;
      }
    } else if (sd_bus_message_skip(message, "v") < 0) {
      return false;
    }

    if (sd_bus_message_exit_container(message) < 0) {
      return false;
    }
  }

  return sd_bus_message_exit_container(message) >= 0;
}

bool MprisService::parseMetadata(sd_bus_message* message, MprisPlayer& player) {
  int result = sd_bus_message_enter_container(message, SD_BUS_TYPE_ARRAY, "{sv}");
  if (result <= 0) {
    return false;
  }

  for (;;) {
    result = sd_bus_message_enter_container(message, SD_BUS_TYPE_DICT_ENTRY, "sv");
    if (result < 0) {
      return false;
    }
    if (result == 0) {
      break;
    }

    const char* key = nullptr;
    result = sd_bus_message_read(message, "s", &key);
    if (result <= 0 || key == nullptr) {
      return false;
    }

    char type = 0;
    const char* contents = nullptr;
    result = sd_bus_message_peek_type(message, &type, &contents);
    if (result <= 0) {
      return false;
    }

    const std::string_view name(key);
    if (type != SD_BUS_TYPE_VARIANT || contents == nullptr) {
      if (sd_bus_message_skip(message, "v") < 0) {
        return false;
      }
    } else if (name == "xesam:artist") {
      if (std::strcmp(contents, "as") == 0) {
        if (!readStringArrayVariant(message, player.artist)) {
          return false;
        }
      } else if (std::strcmp(contents, "s") == 0) {
        if (!readStringVariant(message, player.artist)) {
          return false;
        }
      } else if (sd_bus_message_skip(message, "v") < 0) {
        return false;
      }
    } else if (name == "xesam:title" && std::strcmp(contents, "s") == 0) {
      if (!readStringVariant(message, player.title)) {
        return false;
      }
    } else if (name == "xesam:album" && std::strcmp(contents, "s") == 0) {
      if (!readStringVariant(message, player.album)) {
        return false;
      }
    } else if (name == "mpris:length") {
      std::int64_t length = 0;
      if (readLengthVariant(message, contents, length)) {
        player.length_us = length > 0 ? length : 0;
      }
    } else if (sd_bus_message_skip(message, "v") < 0) {
      return false;
    }

    if (sd_bus_message_exit_container(message) < 0) {
      return false;
    }
  }

  return sd_bus_message_exit_container(message) >= 0;
}

bool MprisService::parseRootProperties(sd_bus_message* message, MprisPlayer& player) {
  int result = sd_bus_message_enter_container(message, SD_BUS_TYPE_ARRAY, "{sv}");
  if (result <= 0) {
    return false;
  }

  for (;;) {
    result = sd_bus_message_enter_container(message, SD_BUS_TYPE_DICT_ENTRY, "sv");
    if (result < 0) {
      return false;
    }
    if (result == 0) {
      break;
    }

    const char* key = nullptr;
    result = sd_bus_message_read(message, "s", &key);
    if (result <= 0 || key == nullptr) {
      return false;
    }

    char type = 0;
    const char* contents = nullptr;
    result = sd_bus_message_peek_type(message, &type, &contents);
    if (result <= 0) {
      return false;
    }

    const std::string_view name(key);
    if (type != SD_BUS_TYPE_VARIANT || contents == nullptr) {
      if (sd_bus_message_skip(message, "v") < 0) {
        return false;
      }
    } else if (name == "Identity" && std::strcmp(contents, "s") == 0) {
      if (!readStringVariant(message, player.identity)) {
        return false;
      }
    } else if (sd_bus_message_skip(message, "v") < 0) {
      return false;
    }

    if (sd_bus_message_exit_container(message) < 0) {
      return false;
    }
  }

  return sd_bus_message_exit_container(message) >= 0;
}

} // namespace obar
