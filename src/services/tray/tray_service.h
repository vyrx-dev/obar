#pragma once

#include <cstddef>
#include <cstdint>
#include <deque>
#include <functional>
#include <map>
#include <optional>
#include <string>
#include <vector>

#include "app/poll_source.h"
#include "services/tray/tray_state.h"

struct sd_bus;
struct sd_bus_error;
struct sd_bus_message;
struct sd_bus_slot;

namespace obar {

// Asynchronous StatusNotifierItem host over the user/session bus. It registers
// with an existing org.kde.StatusNotifierWatcher, discovers registered items,
// refreshes their properties through GetAll, and activates items on click. All
// bus traffic runs from the main poll loop; no reply is awaited synchronously.
class TrayService : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  TrayService() = default;
  ~TrayService() override;

  TrayService(const TrayService&) = delete;
  TrayService& operator=(const TrayService&) = delete;

  bool initialize(ChangeCallback callback, int retry_seconds = 5);
  void shutdown();

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

  [[nodiscard]] const std::vector<TrayItem>& items() const {
    return snapshot_;
  }

  // Queues the SNI Activate method for the item with this key. Errors are
  // ignored: tray items are allowed to disappear at any time.
  void activate(const std::string& key);

private:
  bool openBus();
  void resetBus();
  void connectWatcher();
  void disconnectWatcher();
  void requestWatcherItems();
  void publishItems();
  void clearItems();
  void addRegisteredItem(const std::string& service);
  void removeRegisteredItem(const std::string& service);
  void removeItemsForBus(const std::string& bus_name);
  void requeryForSender(const char* sender);
  void enqueueQuery(const std::string& key);
  void startNextQuery();
  void finishCurrentQuery();
  void logFailureOnce(const char* message);

  static int onNameOwnerChanged(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onWatcherItemRegistered(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onWatcherItemUnregistered(sd_bus_message* message, void* userdata,
                                       sd_bus_error* error);
  static int onItemSignal(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onHostRegistered(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onWatcherItemsReply(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onItemPropertiesReply(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onActivateReply(sd_bus_message* message, void* userdata, sd_bus_error* error);

  static bool parseItemProperties(sd_bus_message* message, TrayItem& item);
  static bool parseIconPixmaps(sd_bus_message* message, std::vector<TrayPixmap>& pixmaps);
  static bool parseRegisteredItems(sd_bus_message* message, std::vector<std::string>& registered);

  sd_bus* bus_ = nullptr;
  sd_bus_slot* name_owner_slot_ = nullptr;
  sd_bus_slot* item_registered_slot_ = nullptr;
  sd_bus_slot* item_unregistered_slot_ = nullptr;
  sd_bus_slot* item_properties_slot_ = nullptr;
  sd_bus_slot* item_signal_slot_ = nullptr;
  int timer_fd_ = -1;
  int retry_seconds_ = 5;

  std::map<std::string, TrayItem> items_;
  std::vector<TrayItem> snapshot_;
  std::uint64_t next_revision_ = 1;
  std::deque<std::string> query_queue_;
  std::optional<std::string> current_query_;
  bool requery_current_ = false;
  bool watcher_registered_ = false;
  bool host_registration_in_flight_ = false;
  bool watcher_items_in_flight_ = false;
  bool failure_logged_ = false;
  ChangeCallback callback_;
};

} // namespace obar
