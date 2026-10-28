#pragma once

#include <cstddef>
#include <deque>
#include <functional>
#include <map>
#include <optional>
#include <string>

#include "app/poll_source.h"
#include "services/mpris/mpris_state.h"

struct sd_bus;
struct sd_bus_error;
struct sd_bus_message;
struct sd_bus_slot;

namespace obar {

// Asynchronous MPRIS client over the user/session bus. Player discovery and
// property reads are driven by the main poll loop; the Wayland thread never
// waits for a D-Bus reply.
class MprisService : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  MprisService() = default;
  ~MprisService() override;

  MprisService(const MprisService&) = delete;
  MprisService& operator=(const MprisService&) = delete;

  bool initialize(ChangeCallback callback, int fallback_seconds = 5);
  void shutdown();

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

  [[nodiscard]] const MediaSnapshot& snapshot() const {
    return snapshot_;
  }

private:
  enum class QueryStage { PlayerProperties, RootProperties };

  bool openBus();
  void resetBus();
  void discoverPlayers();
  bool requestCurrentQuery();
  void startNextPlayerQuery();
  void finishCurrentQuery();
  void enqueuePlayerQuery(const std::string& bus_name);
  void removePlayer(const std::string& bus_name);
  void applyPlayer(const std::string& bus_name, const MprisPlayer& player);
  void publishSnapshot();
  void logFailureOnce(const char* message);

  static int onNameOwnerChanged(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onPropertiesChanged(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onListNamesReply(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onGetAllReply(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static bool parsePlayerProperties(sd_bus_message* message, MprisPlayer& player);
  static bool parseRootProperties(sd_bus_message* message, MprisPlayer& player);
  static bool parseMetadata(sd_bus_message* message, MprisPlayer& player);

  sd_bus* bus_ = nullptr;
  sd_bus_slot* name_owner_slot_ = nullptr;
  sd_bus_slot* properties_slot_ = nullptr;
  int timer_fd_ = -1;
  int fallback_seconds_ = 5;
  std::map<std::string, MprisPlayer> players_;
  std::map<std::string, bool> known_names_;
  std::map<std::string, std::string> owner_names_;
  std::deque<std::string> query_queue_;
  std::optional<std::string> current_query_;
  QueryStage query_stage_ = QueryStage::PlayerProperties;
  bool list_names_in_flight_ = false;
  bool list_names_pending_ = false;
  bool requery_current_ = false;
  bool failure_logged_ = false;
  MediaSnapshot snapshot_;
  ChangeCallback callback_;
};

} // namespace obar
