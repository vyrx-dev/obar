#include "services/compositor/niri_ipc.h"

#include <yyjson.h>

namespace obar {

std::string niriFocusWorkspaceRequest(std::uint64_t id) {
  return "{\"Action\":{\"FocusWorkspace\":{\"reference\":{\"Id\":" + std::to_string(id) + "}}}}\n";
}

std::string niriFocusUpRequest() {
  return "{\"Action\":\"FocusWorkspaceUp\"}\n";
}

std::string niriFocusDownRequest() {
  return "{\"Action\":\"FocusWorkspaceDown\"}\n";
}

NiriReply parseNiriReply(std::string_view line, std::string& error) {
  error.clear();

  yyjson_doc* document = yyjson_read(line.data(), line.size(), 0);
  if (document == nullptr) {
    return NiriReply::Invalid;
  }

  yyjson_val* root = yyjson_doc_get_root(document);
  if (yyjson_is_str(root) &&
      std::string_view(yyjson_get_str(root), yyjson_get_len(root)) == "Handled") {
    yyjson_doc_free(document);
    return NiriReply::Ok;
  }
  if (!yyjson_is_obj(root)) {
    yyjson_doc_free(document);
    return NiriReply::Invalid;
  }

  NiriReply result = NiriReply::Invalid;
  if (yyjson_obj_get(root, "Ok") != nullptr) {
    result = NiriReply::Ok;
  } else {
    yyjson_val* value = yyjson_obj_get(root, "Err");
    if (value != nullptr && yyjson_is_str(value)) {
      error.assign(yyjson_get_str(value), yyjson_get_len(value));
      result = NiriReply::Err;
    }
  }

  yyjson_doc_free(document);
  return result;
}

} // namespace obar
