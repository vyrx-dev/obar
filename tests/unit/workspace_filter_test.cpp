#include <cstdio>
#include <string>
#include <vector>

#include "services/compositor/workspace.h"
#include "widgets/workspace_filter.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

obar::Workspace workspace(std::string name, std::string output, bool focused = false) {
  obar::Workspace result;
  result.name = std::move(name);
  result.output = std::move(output);
  result.focused = focused;
  return result;
}

} // namespace

int main() {
  const std::vector<obar::Workspace> workspaces = {
      workspace("1", "eDP-1", true),
      workspace("2", "eDP-1"),
      workspace("3", "HDMI-A-1"),
  };

  {
    const std::vector<const obar::Workspace*> visible =
        obar::visibleWorkspacesForOutput(workspaces, false, "eDP-1");
    expect(visible.size() == 2, "matching output returns only its workspaces");
    expect(visible.size() == 2 && visible[0]->name == "1" && visible[1]->name == "2",
           "matching output keeps workspace order");
  }

  {
    const std::vector<const obar::Workspace*> visible =
        obar::visibleWorkspacesForOutput(workspaces, false, "HDMI-A-1");
    expect(visible.size() == 1 && visible[0]->name == "3",
           "second output returns only its own workspace");
  }

  {
    const std::vector<const obar::Workspace*> visible =
        obar::visibleWorkspacesForOutput(workspaces, false, "DP-9");
    expect(visible.empty(), "unknown output shows no workspaces instead of leaking another output");
  }

  {
    const std::vector<obar::Workspace> only_other = {workspace("4", "HDMI-A-1")};
    const std::vector<const obar::Workspace*> visible =
        obar::visibleWorkspacesForOutput(only_other, false, "eDP-1");
    expect(visible.empty(), "empty matching list stays empty");
  }

  {
    const std::vector<const obar::Workspace*> visible =
        obar::visibleWorkspacesForOutput(workspaces, true, "eDP-1");
    expect(visible.size() == workspaces.size(), "show_all_outputs returns every workspace");
  }

  {
    const std::vector<obar::Workspace> focused_other = {
        workspace("1", "eDP-1"),
        workspace("3", "HDMI-A-1", true),
    };
    const std::vector<const obar::Workspace*> visible =
        obar::visibleWorkspacesForOutput(focused_other, false, "");
    expect(visible.size() == 1 && visible[0]->name == "3",
           "empty bar output falls back to the focused output");
  }

  {
    const std::vector<obar::Workspace> no_focus = {
        workspace("1", "eDP-1"),
        workspace("3", "HDMI-A-1"),
    };
    const std::vector<const obar::Workspace*> visible =
        obar::visibleWorkspacesForOutput(no_focus, false, "");
    expect(visible.size() == 2, "empty bar output with no focus shows all workspaces");
  }

  {
    const std::vector<obar::Workspace> no_output_focus = {workspace("1", "", true)};
    const std::vector<const obar::Workspace*> visible =
        obar::visibleWorkspacesForOutput(no_output_focus, false, "");
    expect(visible.size() == 1, "focused workspace without an output shows all workspaces");
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d workspace filter test(s) failed\n", failures);
    return 1;
  }
  return 0;
}
