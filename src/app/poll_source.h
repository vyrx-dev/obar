#pragma once

namespace obar {

class PollSource {
public:
  virtual ~PollSource() = default;

  [[nodiscard]] virtual int pollFd() const = 0;
  [[nodiscard]] virtual short pollEvents() const = 0;
  virtual void dispatch(short revents) = 0;
};

} // namespace obar
