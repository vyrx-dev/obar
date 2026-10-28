#pragma once

#include <cstdint>
#include <functional>
#include <memory>
#include <string>
#include <utility>
#include <vector>

#include "input/input.h"

struct wl_compositor;
struct wl_cursor;
struct wl_cursor_theme;
struct wl_display;
struct wl_output;
struct wl_pointer;
struct wl_registry;
struct wl_seat;
struct wl_shm;
struct wl_surface;
struct zwlr_layer_shell_v1;

namespace obar {

enum class PointerEventType { Enter, Leave, Motion, ButtonPress, Scroll };

struct PointerEvent {
  PointerEventType type = PointerEventType::Motion;
  wl_surface* target = nullptr;
  double x = 0.0;
  double y = 0.0;
  MouseButton button = MouseButton::Other;
  double scroll = 0.0;
};

struct OutputInfo {
  wl_output* output = nullptr;
  std::uint32_t registry_name = 0;
  std::string name;
  int scale = 1;
  int width = 0;
  int height = 0;
};

class WaylandBackend {
public:
  using PointerCallback = std::function<void(const PointerEvent&)>;
  using OutputAddedCallback = std::function<void(const OutputInfo&)>;
  using OutputRemovedCallback = std::function<void(wl_output*)>;

  WaylandBackend() = default;
  ~WaylandBackend();

  WaylandBackend(const WaylandBackend&) = delete;
  WaylandBackend& operator=(const WaylandBackend&) = delete;

  bool connect();
  void disconnect();

  [[nodiscard]] bool roundtrip();
  [[nodiscard]] bool flush();
  [[nodiscard]] int fd() const;

  [[nodiscard]] wl_display* display() const {
    return display_;
  }
  [[nodiscard]] wl_compositor* compositor() const {
    return compositor_;
  }
  [[nodiscard]] zwlr_layer_shell_v1* layerShell() const {
    return layer_shell_;
  }
  [[nodiscard]] bool requiredGlobalLost() const {
    return required_global_lost_;
  }

  void setPointerCallback(PointerCallback callback) {
    pointer_callback_ = std::move(callback);
  }
  void setOutputCallbacks(OutputAddedCallback added, OutputRemovedCallback removed) {
    output_added_callback_ = std::move(added);
    output_removed_callback_ = std::move(removed);
  }
  [[nodiscard]] std::vector<OutputInfo> outputs() const;

  // Every bar surface must be registered here before pointer events can reach it.
  void addInputSurface(wl_surface* surface);
  void removeInputSurface(wl_surface* surface);

private:
  struct OutputState {
    WaylandBackend* owner = nullptr;
    OutputInfo info;
    bool announced = false;
  };

  static void handleGlobal(void* data, wl_registry* registry, std::uint32_t name,
                           const char* interface, std::uint32_t version);
  static void handleGlobalRemove(void* data, wl_registry* registry, std::uint32_t name);
  static void handleOutputGeometry(void* data, wl_output* output, std::int32_t x, std::int32_t y,
                                   std::int32_t physical_width, std::int32_t physical_height,
                                   std::int32_t subpixel, const char* make, const char* model,
                                   std::int32_t transform);
  static void handleOutputMode(void* data, wl_output* output, std::uint32_t flags,
                               std::int32_t width, std::int32_t height, std::int32_t refresh);
  static void handleOutputDone(void* data, wl_output* output);
  static void handleOutputScale(void* data, wl_output* output, std::int32_t factor);
  static void handleOutputName(void* data, wl_output* output, const char* name);
  static void handleOutputDescription(void* data, wl_output* output, const char* description);

  static void handleSeatCapabilities(void* data, wl_seat* seat, std::uint32_t capabilities);
  static void handleSeatName(void* data, wl_seat* seat, const char* name);
  static void handlePointerEnter(void* data, wl_pointer* pointer, std::uint32_t serial,
                                 wl_surface* surface, std::int32_t surface_x,
                                 std::int32_t surface_y);
  static void handlePointerLeave(void* data, wl_pointer* pointer, std::uint32_t serial,
                                 wl_surface* surface);
  static void handlePointerMotion(void* data, wl_pointer* pointer, std::uint32_t time,
                                  std::int32_t surface_x, std::int32_t surface_y);
  static void handlePointerButton(void* data, wl_pointer* pointer, std::uint32_t serial,
                                  std::uint32_t time, std::uint32_t button, std::uint32_t state);
  static void handlePointerAxis(void* data, wl_pointer* pointer, std::uint32_t time,
                                std::uint32_t axis, std::int32_t value);
  static void handlePointerFrame(void* data, wl_pointer* pointer);
  static void handlePointerAxisDiscrete(void* data, wl_pointer* pointer, std::uint32_t axis,
                                        std::int32_t discrete);

  void bindGlobal(std::uint32_t name, const char* interface, std::uint32_t version);
  void removeGlobal(std::uint32_t name);
  void announceOutput(OutputState& state);
  void createPointer();
  void destroyPointer();
  void notifyLeave();
  void ensureCursor(std::uint32_t serial);
  void destroyCursor();
  void dispatchPointerEvent(const PointerEvent& event);
  void emitFallbackScroll(double value);
  void flushScrollFrame();
  void resetScrollState();
  [[nodiscard]] bool isInputSurface(wl_surface* surface) const;

  wl_display* display_ = nullptr;
  wl_registry* registry_ = nullptr;
  wl_compositor* compositor_ = nullptr;
  zwlr_layer_shell_v1* layer_shell_ = nullptr;
  wl_seat* seat_ = nullptr;
  wl_pointer* pointer_ = nullptr;
  wl_shm* shm_ = nullptr;
  std::vector<std::unique_ptr<OutputState>> outputs_;
  std::vector<wl_surface*> input_surfaces_;
  wl_surface* entered_surface_ = nullptr;
  wl_cursor_theme* cursor_theme_ = nullptr;
  wl_cursor* cursor_ = nullptr;
  wl_surface* cursor_surface_ = nullptr;
  std::uint32_t compositor_name_ = 0;
  std::uint32_t layer_shell_name_ = 0;
  std::uint32_t seat_name_ = 0;
  std::uint32_t shm_name_ = 0;
  std::uint32_t seat_version_ = 0;
  PointerCallback pointer_callback_;
  OutputAddedCallback output_added_callback_;
  OutputRemovedCallback output_removed_callback_;
  bool required_global_lost_ = false;
  bool pointer_inside_ = false;
  bool cursor_attempted_ = false;
  bool cursor_warned_ = false;
  double pointer_x_ = 0.0;
  double pointer_y_ = 0.0;
  double pending_axis_ = 0.0;
  bool pending_axis_valid_ = false;
  std::int32_t pending_discrete_ = 0;
  bool pending_discrete_valid_ = false;
  double last_scroll_ms_ = 0.0;
  bool last_scroll_valid_ = false;
  bool last_scroll_direction_ = false;
};

} // namespace obar
