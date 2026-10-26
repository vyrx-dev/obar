#include "services/compositor/workspace_actions.h"

#include <cstdio>

namespace obar {

std::optional<std::string> buildWorkspaceActivateCommand(std::string_view name) {
  if (name.empty()) {
    return std::nullopt;
  }

  std::string escaped;
  escaped.reserve(name.size());
  for (const char character : name) {
    if (character == '\n' || character == '\r') {
      return std::nullopt;
    }
    if (character == '\\' || character == '"') {
      escaped.push_back('\\');
    }
    escaped.push_back(character);
  }

  std::string command = "workspace --no-auto-back-and-forth \"";
  command.append(escaped);
  command.push_back('"');
  return command;
}

std::optional<std::size_t> findAdjacentWorkspace(const std::vector<Workspace>& workspaces,
                                                 bool forward) {
  std::optional<std::size_t> focused;
  for (std::size_t index = 0; index < workspaces.size(); ++index) {
    if (workspaces[index].focused) {
      focused = index;
      break;
    }
  }
  if (!focused) {
    return std::nullopt;
  }

  const std::string& output = workspaces[*focused].output;
  std::vector<std::size_t> on_output;
  std::size_t focused_position = 0;
  for (std::size_t index = 0; index < workspaces.size(); ++index) {
    if (workspaces[index].output != output) {
      continue;
    }
    if (index == *focused) {
      focused_position = on_output.size();
    }
    on_output.push_back(index);
  }
  if (on_output.size() <= 1) {
    return std::nullopt;
  }

  const std::size_t count = on_output.size();
  const std::size_t next =
      forward ? (focused_position + 1) % count : (focused_position + count - 1) % count;
  return on_output[next];
}

} // namespace obar
