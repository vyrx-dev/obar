#include <cstdio>
#include <string>
#include <unordered_map>
#include <vector>

#include "services/compositor/sway_workspace_parser.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

} // namespace

int main() {
  const std::string workspaces_json = R"([
    {"num":1,"name":"1","visible":true,"focused":true,"urgent":false,"output":"HEADLESS-1"},
    {"num":2,"name":"2","visible":false,"focused":false,"urgent":true,"output":"HEADLESS-1"}
  ])";

  std::vector<obar::Workspace> workspaces;
  expect(obar::parseSwayWorkspaces(workspaces_json, workspaces), "workspaces parse");
  expect(workspaces.size() == 2, "workspace count");
  if (workspaces.size() == 2) {
    expect(workspaces[0].name == "1", "first workspace name");
    expect(workspaces[0].num == 1, "first workspace number");
    expect(workspaces[0].focused, "first workspace focused");
    expect(workspaces[0].visible, "first workspace visible");
    expect(workspaces[0].output == "HEADLESS-1", "first workspace output");
    expect(workspaces[1].urgent, "second workspace urgent");
    expect(workspaces[1].state() == obar::WorkspaceState::Urgent, "urgent state");
  }

  const std::string tree_json = R"({
    "type":"root",
    "nodes":[{
      "type":"output",
      "name":"OUT1",
      "nodes":[{
        "type":"workspace",
        "name":"1",
        "output":"OUT1",
        "nodes":[
          {"type":"con","window":11,"nodes":[],"floating_nodes":[]},
          {"type":"con","window":null,"app_id":"foot","nodes":[],"floating_nodes":[]},
          {"type":"con","window":null,"app_id":"wrapper","nodes":[
            {"type":"con","window":12,"nodes":[],"floating_nodes":[]}
          ],"floating_nodes":[]},
          {"type":"con","window":99,"app_id":"non-leaf","nodes":[
            {"type":"con","window":13,"nodes":[],"floating_nodes":[]}
          ],"floating_nodes":[]}
        ],
        "floating_nodes":[
          {"type":"floating_con","window":14,"nodes":[],"floating_nodes":[]},
          {"type":"floating_con","window":null,"app_id":"float-wrapper","nodes":[
            {"type":"con","window":15,"nodes":[],"floating_nodes":[]}
          ],"floating_nodes":[]}
        ]
      },{
        "type":"workspace",
        "name":"2",
        "output":"OUT1",
        "nodes":[],
        "floating_nodes":[]
      }]
    },{
      "type":"output",
      "name":"OUT2",
      "nodes":[{
        "type":"workspace",
        "name":"1",
        "output":"OUT2",
        "nodes":[
          {"type":"con","window":21,"nodes":[],"floating_nodes":[]}
        ],
        "floating_nodes":[]
      }]
    }]
  })";

  std::unordered_map<std::string, std::uint32_t> counts;
  expect(obar::parseSwayWindowCounts(tree_json, counts), "tree parse");
  expect(counts[obar::swayWorkspaceKey("OUT1", "1")] == 6,
         "nested wrappers and non-leaves count only leaves");
  expect(counts[obar::swayWorkspaceKey("OUT2", "1")] == 1,
         "same-named workspace on another output is kept separate");
  expect(counts.find(obar::swayWorkspaceKey("OUT1", "2")) == counts.end(),
         "empty workspace has no count");

  expect(obar::parseSwaySuccess(R"({"success":true})"), "success true");
  expect(!obar::parseSwaySuccess(R"({"success":false})"), "success false");
  expect(obar::parseSwaySuccess(R"([{"success":true}])"), "command array success true");
  expect(!obar::parseSwaySuccess(R"([{"success":true},{"success":false}])"),
         "command array with failure");
  expect(!obar::parseSwaySuccess("[]"), "empty command array rejected");

  expect(!obar::parseSwaySuccess("{not json"), "malformed success");

  std::vector<obar::Workspace> malformed_workspaces;
  expect(!obar::parseSwayWorkspaces("{not json", malformed_workspaces), "malformed workspaces");
  expect(malformed_workspaces.empty(), "malformed workspaces leave output empty");

  std::unordered_map<std::string, std::uint32_t> malformed_counts;
  expect(obar::parseSwayWindowCounts(R"({"nodes":"not-an-array"})", malformed_counts),
         "defensive tree parse");
  expect(malformed_counts.empty(), "defensive tree parse leaves counts empty");

  if (failures != 0) {
    std::fprintf(stderr, "%d parser test(s) failed\n", failures);
    return 1;
  }
  std::printf("sway parser tests passed\n");
  return 0;
}
