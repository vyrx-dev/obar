#pragma once

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

struct wl_interface;
struct wl_registry;
struct wl_surface;
struct wl_output;
struct zwlr_layer_shell_v1;
struct zwlr_layer_surface_v1;

enum obar_layer {
  OBAR_LAYER_BACKGROUND = 0,
  OBAR_LAYER_BOTTOM = 1,
  OBAR_LAYER_TOP = 2,
  OBAR_LAYER_OVERLAY = 3,
};

enum obar_anchor {
  OBAR_ANCHOR_TOP = 1,
  OBAR_ANCHOR_BOTTOM = 2,
  OBAR_ANCHOR_LEFT = 4,
  OBAR_ANCHOR_RIGHT = 8,
};

enum obar_keyboard_interactivity {
  OBAR_KEYBOARD_NONE = 0,
  OBAR_KEYBOARD_EXCLUSIVE = 1,
  OBAR_KEYBOARD_ON_DEMAND = 2,
};

struct obar_layer_surface_listener {
  void (*configure)(void* data, struct zwlr_layer_surface_v1* surface, uint32_t serial,
                    uint32_t width, uint32_t height);
  void (*closed)(void* data, struct zwlr_layer_surface_v1* surface);
};

const char* obar_layer_shell_interface_name(void);
const struct wl_interface* obar_layer_shell_interface(void);
void obar_layer_shell_destroy(struct zwlr_layer_shell_v1* shell);

struct zwlr_layer_surface_v1* obar_layer_surface_create(struct zwlr_layer_shell_v1* shell,
                                                        struct wl_surface* surface,
                                                        struct wl_output* output, uint32_t layer,
                                                        const char* name_space);
int obar_layer_surface_add_listener(struct zwlr_layer_surface_v1* surface,
                                    const struct obar_layer_surface_listener* listener, void* data);
void obar_layer_surface_set_size(struct zwlr_layer_surface_v1* surface, uint32_t width,
                                 uint32_t height);
void obar_layer_surface_set_anchor(struct zwlr_layer_surface_v1* surface, uint32_t anchor);
void obar_layer_surface_set_exclusive_zone(struct zwlr_layer_surface_v1* surface, int32_t zone);
void obar_layer_surface_set_keyboard_interactivity(struct zwlr_layer_surface_v1* surface,
                                                   uint32_t keyboard_interactivity);
void obar_layer_surface_ack_configure(struct zwlr_layer_surface_v1* surface, uint32_t serial);
void obar_layer_surface_destroy(struct zwlr_layer_surface_v1* surface);

#ifdef __cplusplus
}
#endif
