#include <cstdio>
#include <string>
#include <utility>
#include <vector>

#include "services/compositor/workspace_actions.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

obar::Workspace workspace(std::string name, std::string output, bool focused) {
  obar::Workspace result;
  result.name = std::move(name);
  result.output = std::move(output);
  result.focused = focused;
  return result;
}

} // namespace

int main() {
  {
    const auto command = obar::buildWorkspaceActivateCommand("2");
    expect(command.has_value(), "plain workspace name builds a command");
    if (command) {
      expect(*command == "workspace --no-auto-back-and-forth \"2\"",
             "plain workspace command shape");
    }
  }

  {
    const auto command = obar::buildWorkspaceActivateCommand("a\\b\"c");
    expect(command.has_value(), "quotes and backslashes are accepted");
    if (command) {
      expect(*command == "workspace --no-auto-back-and-forth \"a\\\\b\\\"c\"",
             "quotes and backslashes are escaped");
    }
  }

  expect(!obar::buildWorkspaceActivateCommand("").has_value(), "empty name rejected");
  expect(!obar::buildWorkspaceActivateCommand("one\ntwo").has_value(), "newline name rejected");
  expect(!obar::buildWorkspaceActivateCommand("one\rtwo").has_value(), "carriage return rejected");

  {
    const std::vector<obar::Workspace> workspaces = {
        workspace("1", "DP-1", false),
        workspace("2", "DP-1", true),
        workspace("3", "DP-1", false),
        workspace("4", "HDMI-1", false),
    };
    const auto next = obar::findAdjacentWorkspace(workspaces, true);
    const auto previous = obar::findAdjacentWorkspace(workspaces, false);
    expect(next.has_value() && *next == 2, "forward adjacent uses same output order");
    expect(previous.has_value() && *previous == 0, "backward adjacent uses same output order");
  }

  {
    const std::vector<obar::Workspace> workspaces = {
        workspace("1", "DP-1", true),
        workspace("2", "DP-1", false),
        workspace("3", "HDMI-1", false),
    };
    const auto next = obar::findAdjacentWorkspace(workspaces, true);
    expect(next.has_value() && *next == 1, "forward adjacent wraps to first same-output item");
  }

  {
    const std::vector<obar::Workspace> workspaces = {
        workspace("1", "DP-1", true),
        workspace("2", "HDMI-1", false),
    };
    expect(!obar::findAdjacentWorkspace(workspaces, true).has_value(),
           "no adjacent workspace on the focused output");
  }

  {
    const std::vector<obar::Workspace> workspaces = {
        workspace("1", "DP-1", false),
        workspace("2", "DP-1", false),
    };
    expect(!obar::findAdjacentWorkspace(workspaces, true).has_value(),
           "no focused workspace has no adjacent target");
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d workspace action test(s) failed\n", failures);
    return 1;
  }
  std::printf("workspace action tests passed\n");
  return 0;
}
