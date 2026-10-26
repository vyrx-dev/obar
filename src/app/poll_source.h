#pragma once

#include <cstddef>

namespace obar {

class PollSource {
public:
  virtual ~PollSource() = default;

  [[nodiscard]] virtual std::size_t pollSourceCount() const = 0;
  [[nodiscard]] virtual int pollFd(std::size_t index) const = 0;
  [[nodiscard]] virtual short pollEvents(std::size_t index) const = 0;
  virtual void dispatch(std::size_t index, short revents) = 0;
};

} // namespace obar
