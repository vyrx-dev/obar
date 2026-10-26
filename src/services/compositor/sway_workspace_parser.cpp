#include "services/compositor/sway_workspace_parser.h"

#include <yyjson.h>

#include <cstring>
#include <utility>

namespace obar {

namespace {

std::string readString(yyjson_val* object, const char* key) {
  yyjson_val* value = yyjson_obj_get(object, key);
  if (value == nullptr || !yyjson_is_str(value)) {
    return {};
  }
  return std::string(yyjson_get_str(value), yyjson_get_len(value));
}

bool readBool(yyjson_val* object, const char* key) {
  yyjson_val* value = yyjson_obj_get(object, key);
  return value != nullptr && yyjson_is_true(value);
}

std::int32_t readInt(yyjson_val* object, const char* key, std::int32_t fallback) {
  yyjson_val* value = yyjson_obj_get(object, key);
  if (value == nullptr || !yyjson_is_int(value)) {
    return fallback;
  }
  return static_cast<std::int32_t>(yyjson_get_int(value));
}

bool arrayHasEntries(yyjson_val* value) {
  return yyjson_is_arr(value) && yyjson_arr_size(value) > 0;
}

void countNodeWindows(yyjson_val* node, const std::string& workspace,
                      std::unordered_map<std::string, std::uint32_t>& counts) {
  if (node == nullptr || !yyjson_is_obj(node)) {
    return;
  }

  std::string current_workspace = workspace;
  yyjson_val* type = yyjson_obj_get(node, "type");
  if (yyjson_is_str(type) && std::strcmp(yyjson_get_str(type), "workspace") == 0) {
    const std::string name = readString(node, "name");
    if (!name.empty()) {
      current_workspace = swayWorkspaceKey(readString(node, "output"), name);
    }
  }

  // Containers can carry app_id/window_properties too. Only true leaves with a
  // window identity are windows; counting parents would double count nested
  // wrappers and floating containers.
  yyjson_val* nodes = yyjson_obj_get(node, "nodes");
  yyjson_val* floating_nodes = yyjson_obj_get(node, "floating_nodes");
  const bool is_leaf = !arrayHasEntries(nodes) && !arrayHasEntries(floating_nodes);

  yyjson_val* window = yyjson_obj_get(node, "window");
  yyjson_val* app_id = yyjson_obj_get(node, "app_id");
  yyjson_val* shell = yyjson_obj_get(node, "shell");
  yyjson_val* window_properties = yyjson_obj_get(node, "window_properties");
  const bool has_x11_window = window != nullptr && yyjson_is_int(window);
  const bool has_wayland_window = (yyjson_is_str(app_id) && yyjson_get_len(app_id) > 0) ||
                                  (yyjson_is_str(shell) && yyjson_get_len(shell) > 0);
  const bool has_window =
      has_x11_window || has_wayland_window ||
      (yyjson_is_obj(window_properties) && yyjson_obj_size(window_properties) > 0);
  if (is_leaf && !current_workspace.empty() && has_window) {
    ++counts[current_workspace];
  }

  if (yyjson_is_arr(nodes)) {
    yyjson_arr_iter iterator;
    yyjson_arr_iter_init(nodes, &iterator);
    while (yyjson_val* child = yyjson_arr_iter_next(&iterator)) {
      countNodeWindows(child, current_workspace, counts);
    }
  }

  if (yyjson_is_arr(floating_nodes)) {
    yyjson_arr_iter iterator;
    yyjson_arr_iter_init(floating_nodes, &iterator);
    while (yyjson_val* child = yyjson_arr_iter_next(&iterator)) {
      countNodeWindows(child, current_workspace, counts);
    }
  }
}

} // namespace

std::string swayWorkspaceKey(std::string_view output, std::string_view name) {
  std::string key;
  key.reserve(output.size() + name.size() + 1);
  key.append(output);
  key.push_back('\x1f');
  key.append(name);
  return key;
}

bool parseSwayWorkspaces(std::string_view json, std::vector<Workspace>& out) {
  out.clear();

  yyjson_doc* document = yyjson_read(json.data(), json.size(), 0);
  if (document == nullptr) {
    return false;
  }

  yyjson_val* root = yyjson_doc_get_root(document);
  if (!yyjson_is_arr(root)) {
    yyjson_doc_free(document);
    return false;
  }

  std::vector<Workspace> parsed;
  yyjson_arr_iter iterator;
  yyjson_arr_iter_init(root, &iterator);
  while (yyjson_val* item = yyjson_arr_iter_next(&iterator)) {
    if (!yyjson_is_obj(item)) {
      continue;
    }

    const std::string name = readString(item, "name");
    if (name.empty()) {
      continue;
    }

    Workspace workspace;
    workspace.name = name;
    workspace.num = readInt(item, "num", 0);
    workspace.focused = readBool(item, "focused");
    workspace.visible = readBool(item, "visible");
    workspace.urgent = readBool(item, "urgent");
    workspace.output = readString(item, "output");
    parsed.push_back(std::move(workspace));
  }

  yyjson_doc_free(document);
  out = std::move(parsed);
  return true;
}

bool parseSwayWindowCounts(std::string_view json,
                           std::unordered_map<std::string, std::uint32_t>& out) {
  out.clear();

  yyjson_doc* document = yyjson_read(json.data(), json.size(), 0);
  if (document == nullptr) {
    return false;
  }

  yyjson_val* root = yyjson_doc_get_root(document);
  if (!yyjson_is_obj(root)) {
    yyjson_doc_free(document);
    return false;
  }

  countNodeWindows(root, {}, out);
  yyjson_doc_free(document);
  return true;
}

bool parseSwaySuccess(std::string_view json) {
  yyjson_doc* document = yyjson_read(json.data(), json.size(), 0);
  if (document == nullptr) {
    return false;
  }

  yyjson_val* root = yyjson_doc_get_root(document);
  bool success = false;
  if (yyjson_is_obj(root)) {
    success = readBool(root, "success");
  } else if (yyjson_is_arr(root)) {
    yyjson_arr_iter iterator;
    yyjson_arr_iter_init(root, &iterator);
    bool any = false;
    success = true;
    while (yyjson_val* item = yyjson_arr_iter_next(&iterator)) {
      any = true;
      if (!yyjson_is_obj(item) || !readBool(item, "success")) {
        success = false;
        break;
      }
    }
    success = success && any;
  }
  yyjson_doc_free(document);
  return success;
}

} // namespace obar
