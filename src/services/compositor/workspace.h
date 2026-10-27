#pragma once

#include <cstdint>
#include <string>
#include <vector>

namespace obar {

enum class WorkspaceState { Empty, Occupied, Active, Urgent };

struct Workspace {
  std::string name;
  std::int32_t num = 0;
  bool focused = false;
  bool visible = false;
  bool urgent = false;
  std::string output;
  std::uint32_t window_count = 0;
  std::uint64_t id = 0;

  [[nodiscard]] bool operator==(const Workspace&) const = default;

  [[nodiscard]] WorkspaceState state() const {
    if (urgent) {
      return WorkspaceState::Urgent;
    }
    if (focused) {
      return WorkspaceState::Active;
    }
    if (window_count > 0) {
      return WorkspaceState::Occupied;
    }
    return WorkspaceState::Empty;
  }
};

using WorkspaceList = std::vector<Workspace>;

} // namespace obar
