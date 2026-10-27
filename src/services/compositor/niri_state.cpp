#include "services/compositor/niri_state.h"

#include <yyjson.h>

#include <algorithm>
#include <cctype>
#include <utility>

namespace obar {

namespace {

int compareOutputNames(const std::string& left, const std::string& right) {
  const std::size_t size = std::min(left.size(), right.size());
  for (std::size_t index = 0; index < size; ++index) {
    const auto left_char =
        static_cast<unsigned char>(std::tolower(static_cast<unsigned char>(left[index])));
    const auto right_char =
        static_cast<unsigned char>(std::tolower(static_cast<unsigned char>(right[index])));
    if (left_char != right_char) {
      return left_char < right_char ? -1 : 1;
    }
  }
  if (left.size() != right.size()) {
    return left.size() < right.size() ? -1 : 1;
  }
  return left.compare(right);
}

bool readU64(yyjson_val* object, const char* key, std::uint64_t& out) {
  yyjson_val* value = yyjson_obj_get(object, key);
  if (value == nullptr || !yyjson_is_uint(value)) {
    return false;
  }
  out = yyjson_get_uint(value);
  return true;
}

bool readBool(yyjson_val* object, const char* key, bool& out) {
  yyjson_val* value = yyjson_obj_get(object, key);
  if (value == nullptr || !yyjson_is_bool(value)) {
    return false;
  }
  out = yyjson_is_true(value);
  return true;
}

bool readNullableString(yyjson_val* object, const char* key, std::optional<std::string>& out) {
  yyjson_val* value = yyjson_obj_get(object, key);
  if (value == nullptr || yyjson_is_null(value)) {
    out.reset();
    return true;
  }
  if (!yyjson_is_str(value)) {
    return false;
  }
  out = std::string(yyjson_get_str(value), yyjson_get_len(value));
  return true;
}

bool readNullableU64(yyjson_val* object, const char* key, std::optional<std::uint64_t>& out) {
  yyjson_val* value = yyjson_obj_get(object, key);
  if (value == nullptr || yyjson_is_null(value)) {
    out.reset();
    return true;
  }
  if (!yyjson_is_uint(value)) {
    return false;
  }
  out = yyjson_get_uint(value);
  return true;
}

bool parseWorkspaces(yyjson_val* event, std::map<std::uint64_t, NiriWorkspace>& out) {
  if (!yyjson_is_obj(event)) {
    return false;
  }
  yyjson_val* array = yyjson_obj_get(event, "workspaces");
  if (!yyjson_is_arr(array)) {
    return false;
  }

  std::map<std::uint64_t, NiriWorkspace> parsed;
  yyjson_arr_iter iterator;
  yyjson_arr_iter_init(array, &iterator);
  while (yyjson_val* item = yyjson_arr_iter_next(&iterator)) {
    if (!yyjson_is_obj(item)) {
      return false;
    }

    NiriWorkspace workspace;
    std::uint64_t idx = 0;
    if (!readU64(item, "id", workspace.id) || !readU64(item, "idx", idx) || idx > 255) {
      return false;
    }
    workspace.idx = static_cast<std::uint8_t>(idx);
    if (!readNullableString(item, "name", workspace.name) ||
        !readNullableString(item, "output", workspace.output) ||
        !readBool(item, "is_urgent", workspace.is_urgent) ||
        !readBool(item, "is_active", workspace.is_active) ||
        !readBool(item, "is_focused", workspace.is_focused) ||
        !readNullableU64(item, "active_window_id", workspace.active_window_id)) {
      return false;
    }

    parsed[workspace.id] = std::move(workspace);
  }

  out = std::move(parsed);
  return true;
}

bool readWindow(yyjson_val* window, std::uint64_t& id, std::optional<std::uint64_t>& workspace_id) {
  if (!yyjson_is_obj(window)) {
    return false;
  }
  return readU64(window, "id", id) && readNullableU64(window, "workspace_id", workspace_id);
}

bool parseWindows(yyjson_val* event, std::unordered_map<std::uint64_t, std::uint64_t>& out) {
  if (!yyjson_is_obj(event)) {
    return false;
  }
  yyjson_val* array = yyjson_obj_get(event, "windows");
  if (!yyjson_is_arr(array)) {
    return false;
  }

  std::unordered_map<std::uint64_t, std::uint64_t> parsed;
  yyjson_arr_iter iterator;
  yyjson_arr_iter_init(array, &iterator);
  while (yyjson_val* item = yyjson_arr_iter_next(&iterator)) {
    std::uint64_t id = 0;
    std::optional<std::uint64_t> workspace_id;
    if (!readWindow(item, id, workspace_id)) {
      return false;
    }
    if (workspace_id) {
      parsed[id] = *workspace_id;
    } else {
      parsed.erase(id);
    }
  }

  out = std::move(parsed);
  return true;
}

} // namespace

bool NiriState::applyEvent(std::string_view line, bool& changed) {
  changed = false;

  yyjson_doc* document = yyjson_read(line.data(), line.size(), 0);
  if (document == nullptr) {
    return false;
  }

  yyjson_val* root = yyjson_doc_get_root(document);
  if (!yyjson_is_obj(root)) {
    yyjson_doc_free(document);
    return false;
  }

  bool ok = true;
  if (yyjson_val* event = yyjson_obj_get(root, "WorkspacesChanged")) {
    std::map<std::uint64_t, NiriWorkspace> parsed;
    ok = parseWorkspaces(event, parsed);
    if (ok) {
      workspaces_ = std::move(parsed);
      ok = refreshSnapshot(changed);
    }
  } else if (yyjson_val* event = yyjson_obj_get(root, "WindowsChanged")) {
    std::unordered_map<std::uint64_t, std::uint64_t> parsed;
    ok = parseWindows(event, parsed);
    if (ok) {
      windows_ = std::move(parsed);
      ok = refreshSnapshot(changed);
    }
  } else if (yyjson_val* event = yyjson_obj_get(root, "WindowOpenedOrChanged")) {
    if (!yyjson_is_obj(event)) {
      ok = false;
    } else {
      yyjson_val* window = yyjson_obj_get(event, "window");
      if (!yyjson_is_obj(window)) {
        window = event;
      }
      std::uint64_t id = 0;
      std::optional<std::uint64_t> workspace_id;
      ok = readWindow(window, id, workspace_id);
      if (ok) {
        if (workspace_id) {
          windows_[id] = *workspace_id;
        } else {
          windows_.erase(id);
        }
        ok = refreshSnapshot(changed);
      }
    }
  } else if (yyjson_val* event = yyjson_obj_get(root, "WindowClosed")) {
    std::uint64_t id = 0;
    ok = yyjson_is_obj(event) && readU64(event, "id", id);
    if (ok) {
      windows_.erase(id);
      ok = refreshSnapshot(changed);
    }
  } else if (yyjson_val* event = yyjson_obj_get(root, "WorkspaceActivated")) {
    std::uint64_t id = 0;
    bool focused = false;
    ok = yyjson_is_obj(event) && readU64(event, "id", id) && readBool(event, "focused", focused);
    if (ok) {
      auto target = workspaces_.find(id);
      if (target != workspaces_.end()) {
        target->second.is_active = true;
        if (focused) {
          for (auto& [workspace_id, workspace] : workspaces_) {
            (void)workspace_id;
            workspace.is_focused = false;
          }
          target->second.is_focused = true;
        }
        if (target->second.output) {
          const std::string& output = *target->second.output;
          for (auto& [workspace_id, workspace] : workspaces_) {
            if (workspace_id != id && workspace.output && *workspace.output == output) {
              workspace.is_active = false;
            }
          }
        }
        ok = refreshSnapshot(changed);
      }
    }
  } else if (yyjson_val* event = yyjson_obj_get(root, "WorkspaceUrgencyChanged")) {
    std::uint64_t id = 0;
    bool urgent = false;
    ok = yyjson_is_obj(event) && readU64(event, "id", id) && readBool(event, "urgent", urgent);
    if (ok) {
      auto target = workspaces_.find(id);
      if (target != workspaces_.end()) {
        target->second.is_urgent = urgent;
        ok = refreshSnapshot(changed);
      }
    }
  } else if (yyjson_val* event = yyjson_obj_get(root, "WorkspaceActiveWindowChanged")) {
    std::uint64_t id = 0;
    std::optional<std::uint64_t> active_window_id;
    ok = yyjson_is_obj(event) && readU64(event, "workspace_id", id) &&
         readNullableU64(event, "active_window_id", active_window_id);
    if (ok) {
      auto target = workspaces_.find(id);
      if (target != workspaces_.end()) {
        target->second.active_window_id = active_window_id;
        ok = refreshSnapshot(changed);
      }
    }
  }

  yyjson_doc_free(document);
  return ok;
}

const std::vector<Workspace>& NiriState::workspaces() const {
  return snapshot_;
}

void NiriState::reset() {
  workspaces_.clear();
  windows_.clear();
  snapshot_.clear();
}

bool NiriState::refreshSnapshot(bool& changed) {
  std::unordered_map<std::uint64_t, std::uint32_t> counts;
  for (const auto& [window_id, workspace_id] : windows_) {
    (void)window_id;
    if (workspaces_.find(workspace_id) != workspaces_.end()) {
      ++counts[workspace_id];
    }
  }

  std::vector<Workspace> next;
  next.reserve(workspaces_.size());
  for (const auto& [workspace_id, workspace] : workspaces_) {
    Workspace out;
    out.id = workspace_id;
    out.name = workspace.name && !workspace.name->empty() ? *workspace.name
                                                          : std::to_string(workspace.idx);
    out.num = workspace.idx;
    out.focused = workspace.is_focused;
    out.visible = workspace.is_active;
    out.urgent = workspace.is_urgent;
    out.output = workspace.output.value_or("");
    const auto count = counts.find(workspace_id);
    out.window_count = count == counts.end() ? 0 : count->second;
    next.push_back(std::move(out));
  }

  std::sort(next.begin(), next.end(), [](const Workspace& left, const Workspace& right) {
    const int output_order = compareOutputNames(left.output, right.output);
    if (output_order != 0) {
      return output_order < 0;
    }
    if (left.num != right.num) {
      return left.num < right.num;
    }
    return left.id < right.id;
  });

  if (next != snapshot_) {
    snapshot_ = std::move(next);
    changed = true;
  }
  return true;
}

} // namespace obar
