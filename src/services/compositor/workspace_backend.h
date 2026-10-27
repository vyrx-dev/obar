#pragma once

#include <cstddef>
#include <functional>
#include <vector>

#include "app/poll_source.h"
#include "services/compositor/workspace.h"

namespace obar {

class WorkspaceBackend : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  ~WorkspaceBackend() override = default;

  virtual bool initialize(ChangeCallback callback) = 0;
  virtual void shutdown() = 0;

  [[nodiscard]] virtual const std::vector<Workspace>& workspaces() const = 0;
  [[nodiscard]] virtual bool connected() const = 0;

  virtual bool activateWorkspace(const Workspace& workspace) = 0;
  virtual bool focusAdjacentWorkspace(bool forward) = 0;
};

class DisabledWorkspaceBackend final : public WorkspaceBackend {
public:
  bool initialize(ChangeCallback /*callback*/) override {
    return true;
  }
  void shutdown() override {}

  [[nodiscard]] std::size_t pollSourceCount() const override {
    return 0;
  }
  [[nodiscard]] int pollFd(std::size_t /*index*/) const override {
    return -1;
  }
  [[nodiscard]] short pollEvents(std::size_t /*index*/) const override {
    return 0;
  }
  void dispatch(std::size_t /*index*/, short /*revents*/) override {}

  [[nodiscard]] const std::vector<Workspace>& workspaces() const override {
    return workspaces_;
  }
  [[nodiscard]] bool connected() const override {
    return false;
  }

  bool activateWorkspace(const Workspace& /*workspace*/) override {
    return false;
  }
  bool focusAdjacentWorkspace(bool /*forward*/) override {
    return false;
  }

private:
  std::vector<Workspace> workspaces_;
};

} // namespace obar
