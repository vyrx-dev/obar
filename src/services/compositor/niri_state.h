#pragma once

#include <cstdint>
#include <map>
#include <optional>
#include <string>
#include <string_view>
#include <unordered_map>
#include <vector>

#include "services/compositor/workspace.h"

namespace obar {

struct NiriWorkspace {
  std::uint64_t id = 0;
  std::uint8_t idx = 0;
  std::optional<std::string> name;
  std::optional<std::string> output;
  bool is_urgent = false;
  bool is_active = false;
  bool is_focused = false;
  std::optional<std::uint64_t> active_window_id;
};

class NiriState {
public:
  // Applies one complete JSON event line. Returns false only for malformed
  // JSON or a recognized event with structurally invalid required fields.
  // Unknown or ignored events return true with changed left false.
  [[nodiscard]] bool applyEvent(std::string_view line, bool& changed);

  [[nodiscard]] const std::vector<Workspace>& workspaces() const;

  void reset();

private:
  [[nodiscard]] bool refreshSnapshot(bool& changed);

  std::map<std::uint64_t, NiriWorkspace> workspaces_;
  std::unordered_map<std::uint64_t, std::uint64_t> windows_;
  std::vector<Workspace> snapshot_;
};

} // namespace obar
