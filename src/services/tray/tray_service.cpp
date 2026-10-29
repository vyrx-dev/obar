#include "services/tray/tray_service.h"

#include <poll.h>
#include <sys/timerfd.h>
#include <systemd/sd-bus.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string_view>
#include <utility>

namespace obar {

namespace {

constexpr const char* kWatcherService = "org.kde.StatusNotifierWatcher";
constexpr const char* kWatcherPath = "/StatusNotifierWatcher";
constexpr const char* kWatcherInterface = "org.kde.StatusNotifierWatcher";
constexpr const char* kItemInterface = "org.kde.StatusNotifierItem";
constexpr const char* kPropertiesInterface = "org.freedesktop.DBus.Properties";

constexpr const char* kNameOwnerRule =
    "type='signal',sender='org.freedesktop.DBus',interface='org.freedesktop.DBus',"
    "member='NameOwnerChanged'";
constexpr const char* kItemRegisteredRule =
    "type='signal',sender='org.kde.StatusNotifierWatcher',path='/StatusNotifierWatcher',"
    "interface='org.kde.StatusNotifierWatcher',member='StatusNotifierItemRegistered'";
constexpr const char* kItemUnregisteredRule =
    "type='signal',sender='org.kde.StatusNotifierWatcher',path='/StatusNotifierWatcher',"
    "interface='org.kde.StatusNotifierWatcher',member='StatusNotifierItemUnregistered'";
constexpr const char* kItemPropertiesRule =
    "type='signal',interface='org.freedesktop.DBus.Properties',member='PropertiesChanged',"
    "arg0='org.kde.StatusNotifierItem'";
constexpr const char* kItemSignalRule = "type='signal',interface='org.kde.StatusNotifierItem'";

constexpr int kDefaultRetrySeconds = 5;
constexpr std::uint64_t kMethodTimeoutUsec = 2 * 1000 * 1000;

bool replyFailed(sd_bus_message* message, sd_bus_error* error) {
  return (error != nullptr && sd_bus_error_is_set(error)) ||
         (message != nullptr && sd_bus_message_is_method_error(message, nullptr) > 0);
}

bool readStringVariant(sd_bus_message* message, std::string& output) {
  const char* value = nullptr;
  if (sd_bus_message_read(message, "v", "s", &value) < 0) {
    return false;
  }
  output = value != nullptr ? value : "";
  return true;
}

std::string itemKey(const std::string& bus_name, const std::string& object_path) {
  return bus_name + object_path;
}

std::pair<std::string, std::string> parseRegisteredItem(const std::string& service) {
  if (service.empty()) {
    return {};
  }
  if (service.front() == '/') {
    // A path-only registration is only meaningful to the watcher that received
    // it together with the sender's unique name. The watcher normally exposes
    // the sender-qualified form through RegisteredStatusNotifierItems.
    return {};
  }

  const std::size_t slash = service.find('/');
  if (slash == std::string::npos) {
    return {service, "/StatusNotifierItem"};
  }
  if (slash == 0 || slash + 1 >= service.size()) {
    return {};
  }
  return {service.substr(0, slash), service.substr(slash)};
}

} // namespace

TrayService::~TrayService() {
  shutdown();
}

bool TrayService::initialize(ChangeCallback callback, int retry_seconds) {
  shutdown();
  callback_ = std::move(callback);
  retry_seconds_ = retry_seconds > 0 ? retry_seconds : kDefaultRetrySeconds;

  timer_fd_ = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
  if (timer_fd_ < 0) {
    std::fprintf(stderr, "obar: [service/tray] timerfd_create failed: %s\n", std::strerror(errno));
    return false;
  }

  itimerspec timer{};
  timer.it_value.tv_sec = retry_seconds_;
  timer.it_interval.tv_sec = retry_seconds_;
  if (timerfd_settime(timer_fd_, 0, &timer, nullptr) < 0) {
    std::fprintf(stderr, "obar: [service/tray] timerfd_settime failed: %s\n", std::strerror(errno));
    close(timer_fd_);
    timer_fd_ = -1;
    return false;
  }

  // A missing watcher or session bus is not fatal: the widget measures zero and
  // the retry timer tries again, logging the reason only once.
  if (openBus()) {
    connectWatcher();
  }
  return true;
}

void TrayService::shutdown() {
  if (name_owner_slot_ != nullptr) {
    sd_bus_slot_unref(name_owner_slot_);
    name_owner_slot_ = nullptr;
  }
  if (item_registered_slot_ != nullptr) {
    sd_bus_slot_unref(item_registered_slot_);
    item_registered_slot_ = nullptr;
  }
  if (item_unregistered_slot_ != nullptr) {
    sd_bus_slot_unref(item_unregistered_slot_);
    item_unregistered_slot_ = nullptr;
  }
  if (item_properties_slot_ != nullptr) {
    sd_bus_slot_unref(item_properties_slot_);
    item_properties_slot_ = nullptr;
  }
  if (item_signal_slot_ != nullptr) {
    sd_bus_slot_unref(item_signal_slot_);
    item_signal_slot_ = nullptr;
  }
  if (bus_ != nullptr) {
    sd_bus_flush_close_unref(bus_);
    bus_ = nullptr;
  }
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }
  items_.clear();
  snapshot_.clear();
  query_queue_.clear();
  current_query_.reset();
  requery_current_ = false;
  watcher_registered_ = false;
  host_registration_in_flight_ = false;
  watcher_items_in_flight_ = false;
  failure_logged_ = false;
  next_revision_ = 1;
  callback_ = nullptr;
}

std::size_t TrayService::pollSourceCount() const {
  std::size_t count = timer_fd_ >= 0 ? 1 : 0;
  count += bus_ != nullptr ? 1 : 0;
  return count;
}

int TrayService::pollFd(std::size_t index) const {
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

short TrayService::pollEvents(std::size_t index) const {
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

void TrayService::dispatch(std::size_t index, short revents) {
  const bool has_timer = timer_fd_ >= 0;
  if (has_timer && index == 0) {
    if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
      std::fprintf(stderr, "obar: [service/tray] timer fd failed (revents=0x%x); retry disabled\n",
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
    if (bus_ == nullptr && !openBus()) {
      return;
    }
    if (!watcher_registered_) {
      connectWatcher();
    }
    return;
  }

  const std::size_t bus_index = has_timer ? 1 : 0;
  if (index != bus_index || bus_ == nullptr) {
    return;
  }

  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    std::fprintf(stderr,
                 "obar: [service/tray] session bus connection failed (revents=0x%x); "
                 "reconnecting\n",
                 static_cast<unsigned>(revents));
    resetBus();
    if (openBus()) {
      connectWatcher();
    }
    return;
  }
  if ((revents & POLLIN) == 0) {
    return;
  }

  for (;;) {
    const int result = sd_bus_process(bus_, nullptr);
    if (result < 0) {
      std::fprintf(stderr, "obar: [service/tray] sd_bus_process failed: %s\n",
                   std::strerror(-result));
      resetBus();
      if (openBus()) {
        connectWatcher();
      }
      return;
    }
    if (result == 0) {
      break;
    }
  }
  sd_bus_flush(bus_);
}

bool TrayService::openBus() {
  if (bus_ != nullptr) {
    return true;
  }

  sd_bus* bus = nullptr;
  const int result = sd_bus_open_user(&bus);
  if (result < 0) {
    logFailureOnce("cannot connect to the session bus; the tray stays hidden");
    return false;
  }
  bus_ = bus;

  const int timeout_result = sd_bus_set_method_call_timeout(bus_, kMethodTimeoutUsec);
  if (timeout_result < 0) {
    std::fprintf(stderr, "obar: [service/tray] sd_bus_set_method_call_timeout failed: %s\n",
                 std::strerror(-timeout_result));
  }

  struct Match {
    sd_bus_slot** slot;
    const char* rule;
    sd_bus_message_handler_t callback;
    const char* label;
  };
  const Match matches[] = {
      {&name_owner_slot_, kNameOwnerRule, &TrayService::onNameOwnerChanged, "NameOwnerChanged"},
      {&item_registered_slot_, kItemRegisteredRule, &TrayService::onWatcherItemRegistered,
       "StatusNotifierItemRegistered"},
      {&item_unregistered_slot_, kItemUnregisteredRule, &TrayService::onWatcherItemUnregistered,
       "StatusNotifierItemUnregistered"},
      {&item_properties_slot_, kItemPropertiesRule, &TrayService::onItemSignal,
       "item PropertiesChanged"},
      {&item_signal_slot_, kItemSignalRule, &TrayService::onItemSignal, "item signal"},
  };
  for (const Match& match : matches) {
    const int match_result = sd_bus_add_match(bus_, match.slot, match.rule, match.callback, this);
    if (match_result < 0) {
      *match.slot = nullptr;
      std::fprintf(stderr, "obar: [service/tray] %s match failed: %s\n", match.label,
                   std::strerror(-match_result));
    }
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

void TrayService::resetBus() {
  disconnectWatcher();
  if (name_owner_slot_ != nullptr) {
    sd_bus_slot_unref(name_owner_slot_);
    name_owner_slot_ = nullptr;
  }
  if (item_registered_slot_ != nullptr) {
    sd_bus_slot_unref(item_registered_slot_);
    item_registered_slot_ = nullptr;
  }
  if (item_unregistered_slot_ != nullptr) {
    sd_bus_slot_unref(item_unregistered_slot_);
    item_unregistered_slot_ = nullptr;
  }
  if (item_properties_slot_ != nullptr) {
    sd_bus_slot_unref(item_properties_slot_);
    item_properties_slot_ = nullptr;
  }
  if (item_signal_slot_ != nullptr) {
    sd_bus_slot_unref(item_signal_slot_);
    item_signal_slot_ = nullptr;
  }
  if (bus_ != nullptr) {
    sd_bus_flush_close_unref(bus_);
    bus_ = nullptr;
  }
}

void TrayService::connectWatcher() {
  if (bus_ == nullptr || watcher_registered_ || host_registration_in_flight_) {
    return;
  }
  const char* unique_name = nullptr;
  if (sd_bus_get_unique_name(bus_, &unique_name) < 0 || unique_name == nullptr ||
      *unique_name == '\0') {
    logFailureOnce("cannot determine the tray host name; the tray stays hidden");
    return;
  }

  host_registration_in_flight_ = true;
  const int result = sd_bus_call_method_async(
      bus_, nullptr, kWatcherService, kWatcherPath, kWatcherInterface, "RegisterStatusNotifierHost",
      &TrayService::onHostRegistered, this, "s", unique_name);
  if (result < 0) {
    host_registration_in_flight_ = false;
    logFailureOnce("cannot register the tray host; the tray stays hidden until a watcher appears");
    return;
  }
  sd_bus_flush(bus_);
}

void TrayService::disconnectWatcher() {
  watcher_registered_ = false;
  host_registration_in_flight_ = false;
  watcher_items_in_flight_ = false;
  clearItems();
}

void TrayService::requestWatcherItems() {
  if (bus_ == nullptr || !watcher_registered_ || watcher_items_in_flight_) {
    return;
  }

  watcher_items_in_flight_ = true;
  const int result = sd_bus_call_method_async(
      bus_, nullptr, kWatcherService, kWatcherPath, kPropertiesInterface, "GetAll",
      &TrayService::onWatcherItemsReply, this, "s", kWatcherInterface);
  if (result < 0) {
    watcher_items_in_flight_ = false;
    logFailureOnce("cannot read registered tray items; waiting for registration signals");
    return;
  }
  sd_bus_flush(bus_);
}

void TrayService::publishItems() {
  std::vector<TrayItem> next;
  next.reserve(items_.size());
  for (const auto& [key, item] : items_) {
    (void)key;
    if (isTrayItemVisible(item)) {
      next.push_back(item);
    }
  }
  if (next == snapshot_) {
    return;
  }
  snapshot_ = std::move(next);
  if (callback_) {
    callback_();
  }
}

void TrayService::clearItems() {
  items_.clear();
  query_queue_.clear();
  current_query_.reset();
  requery_current_ = false;
  publishItems();
}

void TrayService::addRegisteredItem(const std::string& service) {
  const auto [bus_name, object_path] = parseRegisteredItem(service);
  if (bus_name.empty() || object_path.empty()) {
    return;
  }

  const std::string key = itemKey(bus_name, object_path);
  const auto existing = items_.find(key);
  if (existing != items_.end()) {
    enqueueQuery(key);
    return;
  }

  TrayItem item;
  item.key = key;
  item.bus_name = bus_name;
  item.object_path = object_path;
  item.id = bus_name;
  item.revision = next_revision_++;
  items_.emplace(key, std::move(item));
  publishItems();
  enqueueQuery(key);
}

void TrayService::removeRegisteredItem(const std::string& service) {
  const auto [bus_name, object_path] = parseRegisteredItem(service);
  if (bus_name.empty() || object_path.empty()) {
    return;
  }
  const std::string key = itemKey(bus_name, object_path);
  if (items_.erase(key) == 0) {
    return;
  }
  query_queue_.erase(std::remove(query_queue_.begin(), query_queue_.end(), key),
                     query_queue_.end());
  if (current_query_ && *current_query_ == key) {
    requery_current_ = false;
  }
  publishItems();
}

void TrayService::removeItemsForBus(const std::string& bus_name) {
  bool removed = false;
  for (auto iterator = items_.begin(); iterator != items_.end();) {
    if (iterator->second.bus_name == bus_name) {
      const std::string key = iterator->first;
      iterator = items_.erase(iterator);
      query_queue_.erase(std::remove(query_queue_.begin(), query_queue_.end(), key),
                         query_queue_.end());
      if (current_query_ && *current_query_ == key) {
        requery_current_ = false;
      }
      removed = true;
    } else {
      ++iterator;
    }
  }
  if (removed) {
    publishItems();
  }
}

void TrayService::requeryForSender(const char* sender) {
  if (bus_ == nullptr) {
    return;
  }

  bool matched = false;
  for (const auto& [key, item] : items_) {
    if (sender != nullptr && item.bus_name == sender) {
      enqueueQuery(key);
      matched = true;
    }
  }
  if (matched) {
    return;
  }
  // Some items register under a well-known bus name while signals arrive from
  // their unique connection name. Refreshing every item is cheap and avoids
  // maintaining a second owner map.
  for (const auto& [key, item] : items_) {
    (void)item;
    enqueueQuery(key);
  }
}

void TrayService::enqueueQuery(const std::string& key) {
  if (!items_.contains(key)) {
    return;
  }
  if (current_query_ && *current_query_ == key) {
    requery_current_ = true;
    return;
  }
  if (std::find(query_queue_.begin(), query_queue_.end(), key) != query_queue_.end()) {
    return;
  }
  query_queue_.push_back(key);
  startNextQuery();
}

void TrayService::startNextQuery() {
  if (bus_ == nullptr || !watcher_registered_ || current_query_) {
    return;
  }

  while (!current_query_ && !query_queue_.empty()) {
    std::string key = std::move(query_queue_.front());
    query_queue_.pop_front();
    const auto item = items_.find(key);
    if (item == items_.end()) {
      continue;
    }

    current_query_ = std::move(key);
    requery_current_ = false;
    const int result =
        sd_bus_call_method_async(bus_, nullptr, item->second.bus_name.c_str(),
                                 item->second.object_path.c_str(), kPropertiesInterface, "GetAll",
                                 &TrayService::onItemPropertiesReply, this, "s", kItemInterface);
    if (result < 0) {
      logFailureOnce("cannot read a tray item's properties");
      current_query_.reset();
      continue;
    }
    sd_bus_flush(bus_);
  }
}

void TrayService::finishCurrentQuery() {
  const std::optional<std::string> finished = current_query_;
  current_query_.reset();

  if (requery_current_) {
    requery_current_ = false;
    if (finished && items_.contains(*finished)) {
      query_queue_.push_front(*finished);
    }
  }
  startNextQuery();
}

void TrayService::logFailureOnce(const char* message) {
  if (failure_logged_) {
    return;
  }
  std::fprintf(stderr, "obar: [service/tray] %s\n", message);
  failure_logged_ = true;
}

void TrayService::activate(const std::string& key) {
  if (bus_ == nullptr) {
    return;
  }
  const auto item = items_.find(key);
  if (item == items_.end()) {
    return;
  }

  const int result = sd_bus_call_method_async(
      bus_, nullptr, item->second.bus_name.c_str(), item->second.object_path.c_str(),
      kItemInterface, "Activate", &TrayService::onActivateReply, this, "ii", 0, 0);
  if (result < 0) {
    logFailureOnce("cannot activate a tray item");
    return;
  }
  sd_bus_flush(bus_);
}

int TrayService::onNameOwnerChanged(sd_bus_message* message, void* userdata, sd_bus_error* error) {
  (void)error;
  auto* service = static_cast<TrayService*>(userdata);
  if (service == nullptr || message == nullptr) {
    return 0;
  }

  const char* name = nullptr;
  const char* old_owner = nullptr;
  const char* new_owner = nullptr;
  if (sd_bus_message_read(message, "sss", &name, &old_owner, &new_owner) < 0 || name == nullptr) {
    return 0;
  }

  if (std::strcmp(name, kWatcherService) == 0) {
    if (new_owner == nullptr || *new_owner == '\0') {
      service->disconnectWatcher();
    } else {
      service->disconnectWatcher();
      service->failure_logged_ = false;
      service->connectWatcher();
    }
    return 0;
  }

  if (new_owner == nullptr || *new_owner == '\0') {
    service->removeItemsForBus(name);
    return 0;
  }
  for (const auto& [key, item] : service->items_) {
    if (item.bus_name == name) {
      service->enqueueQuery(key);
    }
  }
  (void)old_owner;
  return 0;
}

int TrayService::onWatcherItemRegistered(sd_bus_message* message, void* userdata,
                                         sd_bus_error* error) {
  (void)error;
  auto* service = static_cast<TrayService*>(userdata);
  if (service == nullptr || message == nullptr) {
    return 0;
  }

  const char* registered = nullptr;
  if (sd_bus_message_read(message, "s", &registered) < 0 || registered == nullptr) {
    return 0;
  }
  service->addRegisteredItem(registered);
  return 0;
}

int TrayService::onWatcherItemUnregistered(sd_bus_message* message, void* userdata,
                                           sd_bus_error* error) {
  (void)error;
  auto* service = static_cast<TrayService*>(userdata);
  if (service == nullptr || message == nullptr) {
    return 0;
  }

  const char* registered = nullptr;
  if (sd_bus_message_read(message, "s", &registered) < 0 || registered == nullptr) {
    return 0;
  }
  service->removeRegisteredItem(registered);
  return 0;
}

int TrayService::onItemSignal(sd_bus_message* message, void* userdata, sd_bus_error* error) {
  (void)error;
  auto* service = static_cast<TrayService*>(userdata);
  if (service == nullptr || message == nullptr) {
    return 0;
  }

  const char* interface = sd_bus_message_get_interface(message);
  if (interface != nullptr && std::strcmp(interface, kPropertiesInterface) == 0) {
    const char* changed_interface = nullptr;
    if (sd_bus_message_read(message, "s", &changed_interface) <= 0 ||
        changed_interface == nullptr || std::strcmp(changed_interface, kItemInterface) != 0) {
      return 0;
    }
  }
  service->requeryForSender(sd_bus_message_get_sender(message));
  return 0;
}

int TrayService::onHostRegistered(sd_bus_message* message, void* userdata, sd_bus_error* error) {
  auto* service = static_cast<TrayService*>(userdata);
  if (service == nullptr) {
    return 0;
  }

  service->host_registration_in_flight_ = false;
  if (replyFailed(message, error)) {
    service->watcher_registered_ = false;
    service->logFailureOnce(
        "org.kde.StatusNotifierWatcher is unavailable; the tray stays hidden until it appears");
    return 0;
  }

  service->watcher_registered_ = true;
  service->failure_logged_ = false;
  service->startNextQuery();
  service->requestWatcherItems();
  return 0;
}

int TrayService::onWatcherItemsReply(sd_bus_message* message, void* userdata, sd_bus_error* error) {
  auto* service = static_cast<TrayService*>(userdata);
  if (service == nullptr) {
    return 0;
  }

  service->watcher_items_in_flight_ = false;
  if (replyFailed(message, error) || message == nullptr) {
    service->logFailureOnce("cannot read registered tray items; waiting for registration signals");
    return 0;
  }

  std::vector<std::string> registered;
  if (!parseRegisteredItems(message, registered)) {
    service->logFailureOnce("cannot parse registered tray items; waiting for registration signals");
    return 0;
  }

  service->failure_logged_ = false;
  for (const std::string& item : registered) {
    service->addRegisteredItem(item);
  }
  return 0;
}

int TrayService::onItemPropertiesReply(sd_bus_message* message, void* userdata,
                                       sd_bus_error* error) {
  auto* service = static_cast<TrayService*>(userdata);
  if (service == nullptr || !service->current_query_) {
    return 0;
  }

  const std::string key = *service->current_query_;
  const auto existing = service->items_.find(key);
  if (existing == service->items_.end()) {
    service->finishCurrentQuery();
    return 0;
  }

  if (replyFailed(message, error) || message == nullptr) {
    // The watcher still lists the item, so a transient property failure must not
    // remove its slot. Keep the last known content (or the registration
    // placeholder) until the watcher unregisters the item or it reports again.
    service->logFailureOnce("cannot read a tray item's properties; keeping a placeholder");
    service->finishCurrentQuery();
    return 0;
  }

  TrayItem next = existing->second;
  if (!parseItemProperties(message, next)) {
    service->logFailureOnce("cannot parse a tray item's properties");
    service->finishCurrentQuery();
    return 0;
  }

  if (!trayItemContentEqual(next, existing->second)) {
    next.revision = service->next_revision_++;
    existing->second = std::move(next);
    service->publishItems();
  }
  service->finishCurrentQuery();
  return 0;
}

int TrayService::onActivateReply(sd_bus_message* message, void* userdata, sd_bus_error* error) {
  (void)message;
  (void)userdata;
  (void)error;
  return 0;
}

bool TrayService::parseItemProperties(sd_bus_message* message, TrayItem& item) {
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
    bool handled = false;
    if (type == SD_BUS_TYPE_VARIANT && contents != nullptr) {
      if (name == "Id" && std::strcmp(contents, "s") == 0) {
        handled = true;
        if (!readStringVariant(message, item.id)) {
          return false;
        }
      } else if (name == "Title" && std::strcmp(contents, "s") == 0) {
        handled = true;
        if (!readStringVariant(message, item.title)) {
          return false;
        }
      } else if (name == "Status" && std::strcmp(contents, "s") == 0) {
        handled = true;
        if (!readStringVariant(message, item.status)) {
          return false;
        }
      } else if (name == "IconName" && std::strcmp(contents, "s") == 0) {
        handled = true;
        if (!readStringVariant(message, item.icon_name)) {
          return false;
        }
      } else if (name == "IconThemePath" && std::strcmp(contents, "s") == 0) {
        handled = true;
        if (!readStringVariant(message, item.icon_theme_path)) {
          return false;
        }
      } else if (name == "IconPixmap" && std::strcmp(contents, "a(iiay)") == 0) {
        handled = true;
        std::vector<TrayPixmap> pixmaps;
        if (sd_bus_message_enter_container(message, SD_BUS_TYPE_VARIANT, "a(iiay)") <= 0) {
          return false;
        }
        if (!parseIconPixmaps(message, pixmaps)) {
          return false;
        }
        if (sd_bus_message_exit_container(message) < 0) {
          return false;
        }
        item.pixmaps = std::move(pixmaps);
      }
    }

    if (!handled && sd_bus_message_skip(message, "v") < 0) {
      return false;
    }
    if (sd_bus_message_exit_container(message) < 0) {
      return false;
    }
  }

  return sd_bus_message_exit_container(message) >= 0;
}

bool TrayService::parseIconPixmaps(sd_bus_message* message, std::vector<TrayPixmap>& pixmaps) {
  int result = sd_bus_message_enter_container(message, SD_BUS_TYPE_ARRAY, "(iiay)");
  if (result <= 0) {
    return result == 0;
  }

  for (;;) {
    result = sd_bus_message_enter_container(message, SD_BUS_TYPE_STRUCT, "iiay");
    if (result < 0) {
      return false;
    }
    if (result == 0) {
      break;
    }

    std::int32_t width = 0;
    std::int32_t height = 0;
    if (sd_bus_message_read(message, "ii", &width, &height) < 0) {
      return false;
    }

    const void* data = nullptr;
    std::size_t size = 0;
    if (sd_bus_message_read_array(message, 'y', &data, &size) < 0) {
      return false;
    }

    TrayPixmap pixmap;
    pixmap.width = width;
    pixmap.height = height;
    if (data != nullptr && size > 0) {
      const auto* bytes = static_cast<const std::uint8_t*>(data);
      pixmap.argb32.assign(bytes, bytes + size);
    }
    pixmaps.push_back(std::move(pixmap));

    if (sd_bus_message_exit_container(message) < 0) {
      return false;
    }
  }

  return sd_bus_message_exit_container(message) >= 0;
}

bool TrayService::parseRegisteredItems(sd_bus_message* message,
                                       std::vector<std::string>& registered) {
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

    bool handled = false;
    if (type == SD_BUS_TYPE_VARIANT && contents != nullptr && std::strcmp(contents, "as") == 0 &&
        std::string_view(key) == "RegisteredStatusNotifierItems") {
      handled = true;
      if (sd_bus_message_enter_container(message, SD_BUS_TYPE_VARIANT, "as") <= 0) {
        return false;
      }
      const int array_result = sd_bus_message_enter_container(message, SD_BUS_TYPE_ARRAY, "s");
      if (array_result < 0) {
        return false;
      }
      if (array_result > 0) {
        for (;;) {
          const char* value = nullptr;
          result = sd_bus_message_read(message, "s", &value);
          if (result < 0) {
            return false;
          }
          if (result == 0) {
            break;
          }
          if (value != nullptr && *value != '\0') {
            registered.emplace_back(value);
          }
        }
        if (sd_bus_message_exit_container(message) < 0) {
          return false;
        }
      }
      if (sd_bus_message_exit_container(message) < 0) {
        return false;
      }
    }

    if (!handled && sd_bus_message_skip(message, "v") < 0) {
      return false;
    }
    if (sd_bus_message_exit_container(message) < 0) {
      return false;
    }
  }

  return sd_bus_message_exit_container(message) >= 0;
}

} // namespace obar
