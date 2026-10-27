#include <cstdio>
#include <string>
#include <vector>

#include "services/compositor/niri_ipc.h"
#include "services/compositor/niri_state.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

const obar::Workspace* findWorkspace(const std::vector<obar::Workspace>& workspaces,
                                     std::uint64_t id) {
  for (const auto& workspace : workspaces) {
    if (workspace.id == id) {
      return &workspace;
    }
  }
  return nullptr;
}

bool windowCount(const std::vector<obar::Workspace>& workspaces, std::uint64_t id,
                 std::uint32_t expected) {
  const auto* workspace = findWorkspace(workspaces, id);
  return workspace != nullptr && workspace->window_count == expected;
}

const char* kWorkspacesChanged =
    R"({"WorkspacesChanged":{"workspaces":[{"id":10,"idx":2,"name":null,"output":"eDP-1","is_urgent":false,"is_active":false,"is_focused":false,"active_window_id":null},{"id":12,"idx":4,"name":null,"output":"HDMI-A-1","is_urgent":false,"is_active":false,"is_focused":false,"active_window_id":null},{"id":11,"idx":3,"name":null,"output":"HDMI-A-1","is_urgent":false,"is_active":true,"is_focused":true,"active_window_id":52},{"id":7,"idx":1,"name":null,"output":"HDMI-A-1","is_urgent":false,"is_active":false,"is_focused":false,"active_window_id":31},{"id":8,"idx":2,"name":null,"output":"HDMI-A-1","is_urgent":false,"is_active":false,"is_focused":false,"active_window_id":30},{"id":9,"idx":1,"name":null,"output":"eDP-1","is_urgent":false,"is_active":true,"is_focused":false,"active_window_id":26}]}})";

const char* kWindowsChanged =
    R"({"WindowsChanged":{"windows":[{"id":46,"title":"x","app_id":"foot","pid":20122,"workspace_id":11,"is_focused":false},{"id":30,"title":"x","app_id":"brave-browser","pid":14403,"workspace_id":8,"is_focused":false},{"id":50,"title":"x","app_id":"brave-browser","pid":14403,"workspace_id":11,"is_focused":false},{"id":52,"title":"x","app_id":"foot","pid":22192,"workspace_id":11,"is_focused":true},{"id":53,"title":"x","app_id":"foot","pid":22487,"workspace_id":11,"is_focused":false},{"id":26,"title":"x","app_id":"brave-browser","pid":14403,"workspace_id":9,"is_focused":false},{"id":31,"title":"x","app_id":"brave-browser","pid":14403,"workspace_id":7,"is_focused":false}]}})";

} // namespace

int main() {
  {
    obar::NiriState state;
    bool changed = false;

    expect(state.applyEvent(kWorkspacesChanged, changed), "live workspaces parse");
    expect(changed, "live workspaces changed");

    expect(state.applyEvent(kWindowsChanged, changed), "live windows parse");
    expect(changed, "live windows changed");

    const auto& workspaces = state.workspaces();
    expect(workspaces.size() == 6, "live workspace count");

    if (workspaces.size() == 6) {
      expect(workspaces[0].output == "eDP-1" && workspaces[0].num == 1 && workspaces[0].id == 9,
             "sorted eDP-1 idx1");
      expect(workspaces[1].output == "eDP-1" && workspaces[1].num == 2 && workspaces[1].id == 10,
             "sorted eDP-1 idx2");
      expect(workspaces[2].output == "HDMI-A-1" && workspaces[2].num == 1 && workspaces[2].id == 7,
             "sorted HDMI-A-1 idx1");
      expect(workspaces[3].output == "HDMI-A-1" && workspaces[3].num == 2 && workspaces[3].id == 8,
             "sorted HDMI-A-1 idx2");
      expect(workspaces[4].output == "HDMI-A-1" && workspaces[4].num == 3 && workspaces[4].id == 11,
             "sorted HDMI-A-1 idx3");
      expect(workspaces[5].output == "HDMI-A-1" && workspaces[5].num == 4 && workspaces[5].id == 12,
             "sorted HDMI-A-1 idx4");

      expect(workspaces[0].name == "1" && workspaces[1].name == "2" && workspaces[2].name == "1" &&
                 workspaces[3].name == "2" && workspaces[4].name == "3" &&
                 workspaces[5].name == "4",
             "unnamed workspaces fall back to index strings");
    }

    const auto* focused = findWorkspace(workspaces, 11);
    expect(focused != nullptr && focused->focused, "focused workspace id 11");

    const auto* ws9 = findWorkspace(workspaces, 9);
    const auto* ws10 = findWorkspace(workspaces, 10);
    const auto* ws7 = findWorkspace(workspaces, 7);
    const auto* ws8 = findWorkspace(workspaces, 8);
    const auto* ws11 = findWorkspace(workspaces, 11);
    const auto* ws12 = findWorkspace(workspaces, 12);
    expect(ws9 != nullptr && ws9->window_count == 1, "workspace 9 window count");
    expect(ws10 != nullptr && ws10->window_count == 0, "workspace 10 window count");
    expect(ws7 != nullptr && ws7->window_count == 1, "workspace 7 window count");
    expect(ws8 != nullptr && ws8->window_count == 1, "workspace 8 window count");
    expect(ws11 != nullptr && ws11->window_count == 4, "workspace 11 window count");
    expect(ws12 != nullptr && ws12->window_count == 0, "workspace 12 window count");

    expect(state.applyEvent(kWorkspacesChanged, changed), "same workspaces parse");
    expect(!changed, "identical workspaces are unchanged");
  }

  {
    obar::NiriState state;
    bool changed = false;
    const std::string named =
        R"({"WorkspacesChanged":{"workspaces":[{"id":20,"idx":5,"name":"web","output":"eDP-1","is_urgent":false,"is_active":true,"is_focused":true,"active_window_id":null}]}})";
    expect(state.applyEvent(named, changed), "named workspace parse");
    expect(state.workspaces().size() == 1, "named workspace count");
    if (!state.workspaces().empty()) {
      expect(state.workspaces()[0].name == "web", "named workspace preserved");
      expect(state.workspaces()[0].window_count == 0, "window-less workspace count is zero");
    }
  }

  {
    obar::NiriState state;
    bool changed = false;
    const std::string workspaces =
        R"({"WorkspacesChanged":{"workspaces":[{"id":1,"idx":1,"name":null,"output":"eDP-1","is_urgent":false,"is_active":true,"is_focused":true,"active_window_id":null},{"id":2,"idx":2,"name":null,"output":"eDP-1","is_urgent":false,"is_active":false,"is_focused":false,"active_window_id":null}]}})";
    expect(state.applyEvent(workspaces, changed), "window test workspaces parse");

    expect(
        state.applyEvent(
            R"({"WindowOpenedOrChanged":{"window":{"id":100,"title":"x","app_id":"foot","pid":1,"workspace_id":1,"is_focused":false}}})",
            changed),
        "nested WindowOpenedOrChanged parse");
    expect(changed, "opened window changes state");
    expect(windowCount(state.workspaces(), 1, 1), "opened window increments workspace count");
    expect(windowCount(state.workspaces(), 2, 0), "other workspace count stays zero");

    expect(state.applyEvent(R"({"WindowOpenedOrChanged":{"id":100,"workspace_id":2}})", changed),
           "direct WindowOpenedOrChanged parse");
    expect(windowCount(state.workspaces(), 1, 0), "moving a window decrements the old workspace");
    expect(windowCount(state.workspaces(), 2, 1), "moving a window increments the new workspace");

    expect(state.applyEvent(R"({"WindowClosed":{"id":100}})", changed), "WindowClosed parse");
    expect(windowCount(state.workspaces(), 2, 0), "closed window decrements the workspace count");
  }

  {
    obar::NiriState state;
    bool changed = false;
    const std::string workspaces =
        R"({"WorkspacesChanged":{"workspaces":[{"id":1,"idx":1,"name":null,"output":"eDP-1","is_urgent":false,"is_active":true,"is_focused":true,"active_window_id":null},{"id":2,"idx":2,"name":null,"output":"eDP-1","is_urgent":false,"is_active":false,"is_focused":false,"active_window_id":null},{"id":3,"idx":1,"name":null,"output":"HDMI-A-1","is_urgent":false,"is_active":true,"is_focused":false,"active_window_id":null}]}})";
    expect(state.applyEvent(workspaces, changed), "activation workspaces parse");

    expect(state.applyEvent(R"({"WorkspaceActivated":{"id":2,"focused":true}})", changed),
           "WorkspaceActivated focused parse");
    expect(changed, "activation changes state");
    const auto* ws1 = findWorkspace(state.workspaces(), 1);
    const auto* ws2 = findWorkspace(state.workspaces(), 2);
    const auto* ws3 = findWorkspace(state.workspaces(), 3);
    expect(ws2 != nullptr && ws2->focused && ws2->visible,
           "activated workspace is focused and visible");
    expect(ws1 != nullptr && !ws1->focused && !ws1->visible,
           "previous active workspace on the same output is cleared");
    expect(ws3 != nullptr && !ws3->focused && ws3->visible,
           "focused workspace on another output stays active");

    expect(state.applyEvent(R"({"WorkspaceActivated":{"id":3,"focused":false}})", changed),
           "WorkspaceActivated unfocused parse");
    ws2 = findWorkspace(state.workspaces(), 2);
    ws3 = findWorkspace(state.workspaces(), 3);
    expect(ws2 != nullptr && ws2->focused && ws2->visible,
           "focused workspace stays focused after another output activates");
    expect(ws3 != nullptr && !ws3->focused && ws3->visible,
           "unfocused activation makes the workspace active only");

    expect(state.applyEvent(R"({"WorkspaceUrgencyChanged":{"id":1,"urgent":true}})", changed),
           "WorkspaceUrgencyChanged parse");
    ws1 = findWorkspace(state.workspaces(), 1);
    expect(ws1 != nullptr && ws1->urgent, "urgency event updates workspace");
    expect(ws1 != nullptr && ws1->state() == obar::WorkspaceState::Urgent,
           "urgent workspace state");

    expect(state.applyEvent(
               R"({"WorkspaceActiveWindowChanged":{"workspace_id":1,"active_window_id":99}})",
               changed),
           "WorkspaceActiveWindowChanged parse");
    expect(!changed, "active window change does not alter the workspace snapshot");
    expect(ws1 != nullptr && ws1->window_count == 0,
           "active window change does not affect window counts");
  }

  {
    obar::NiriState state;
    bool changed = true;
    expect(!state.applyEvent("{not json", changed), "malformed JSON rejected");
    expect(!state.applyEvent(R"({"WorkspacesChanged":{"workspaces":[{"idx":2}]}})", changed),
           "missing required workspace id rejected");
    expect(state.applyEvent(R"({"WindowFocusChanged":{"id":1}})", changed),
           "ignored event accepted");
    expect(!changed, "ignored event leaves changed false");
    expect(state.applyEvent(R"({"Ok":{"Handled":true}})", changed), "Ok reply event accepted");
    expect(!changed, "Ok reply leaves changed false");
  }

  {
    expect(obar::niriFocusWorkspaceRequest(42) ==
               "{\"Action\":{\"FocusWorkspace\":{\"reference\":{\"Id\":42}}}}\n",
           "focus workspace request string");
    expect(obar::niriFocusUpRequest() == "{\"Action\":\"FocusWorkspaceUp\"}\n",
           "focus up request string");
    expect(obar::niriFocusDownRequest() == "{\"Action\":\"FocusWorkspaceDown\"}\n",
           "focus down request string");

    std::string error = "stale";
    expect(obar::parseNiriReply(R"({"Ok":null})", error) == obar::NiriReply::Ok, "Ok reply parses");
    expect(error.empty(), "Ok reply clears error");

    error.clear();
    expect(obar::parseNiriReply(R"({"Err":"boom"})", error) == obar::NiriReply::Err,
           "Err reply parses");
    expect(error == "boom", "Err reply copies the error string");

    error.clear();
    expect(obar::parseNiriReply(R"({"Err":5})", error) == obar::NiriReply::Invalid,
           "non-string Err is invalid");
    expect(obar::parseNiriReply(R"({"Handled":true})", error) == obar::NiriReply::Invalid,
           "unknown reply object is invalid");
    expect(obar::parseNiriReply("{not json", error) == obar::NiriReply::Invalid,
           "malformed reply is invalid");
    expect(obar::parseNiriReply(R"("Handled")", error) == obar::NiriReply::Ok,
           "unit Handled reply parses");
    expect(error.empty(), "Handled reply clears error");
    expect(obar::parseNiriReply("null", error) == obar::NiriReply::Invalid,
           "non-object reply is invalid");
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d niri state test(s) failed\n", failures);
    return 1;
  }
  std::printf("niri state tests passed\n");
  return 0;
}
