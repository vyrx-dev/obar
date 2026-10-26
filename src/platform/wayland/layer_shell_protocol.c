#include "platform/wayland/layer_shell_protocol.h"

#include "wlr-layer-shell-unstable-v1-client-protocol.h"

_Static_assert((int)OBAR_LAYER_BACKGROUND == (int)ZWLR_LAYER_SHELL_V1_LAYER_BACKGROUND,
               "layer enum mismatch");
_Static_assert((int)OBAR_LAYER_BOTTOM == (int)ZWLR_LAYER_SHELL_V1_LAYER_BOTTOM,
               "layer enum mismatch");
_Static_assert((int)OBAR_LAYER_TOP == (int)ZWLR_LAYER_SHELL_V1_LAYER_TOP, "layer enum mismatch");
_Static_assert((int)OBAR_LAYER_OVERLAY == (int)ZWLR_LAYER_SHELL_V1_LAYER_OVERLAY,
               "layer enum mismatch");

_Static_assert((int)OBAR_ANCHOR_TOP == (int)ZWLR_LAYER_SURFACE_V1_ANCHOR_TOP,
               "anchor enum mismatch");
_Static_assert((int)OBAR_ANCHOR_BOTTOM == (int)ZWLR_LAYER_SURFACE_V1_ANCHOR_BOTTOM,
               "anchor enum mismatch");
_Static_assert((int)OBAR_ANCHOR_LEFT == (int)ZWLR_LAYER_SURFACE_V1_ANCHOR_LEFT,
               "anchor enum mismatch");
_Static_assert((int)OBAR_ANCHOR_RIGHT == (int)ZWLR_LAYER_SURFACE_V1_ANCHOR_RIGHT,
               "anchor enum mismatch");

_Static_assert((int)OBAR_KEYBOARD_NONE == (int)ZWLR_LAYER_SURFACE_V1_KEYBOARD_INTERACTIVITY_NONE,
               "keyboard enum mismatch");
_Static_assert((int)OBAR_KEYBOARD_EXCLUSIVE ==
                   (int)ZWLR_LAYER_SURFACE_V1_KEYBOARD_INTERACTIVITY_EXCLUSIVE,
               "keyboard enum mismatch");
_Static_assert((int)OBAR_KEYBOARD_ON_DEMAND ==
                   (int)ZWLR_LAYER_SURFACE_V1_KEYBOARD_INTERACTIVITY_ON_DEMAND,
               "keyboard enum mismatch");

const char* obar_layer_shell_interface_name(void) {
  return zwlr_layer_shell_v1_interface.name;
}

const struct wl_interface* obar_layer_shell_interface(void) {
  return &zwlr_layer_shell_v1_interface;
}

void obar_layer_shell_destroy(struct zwlr_layer_shell_v1* shell) {
  if (shell == NULL) {
    return;
  }
  if (wl_proxy_get_version((struct wl_proxy*)shell) >= ZWLR_LAYER_SHELL_V1_DESTROY_SINCE_VERSION) {
    zwlr_layer_shell_v1_destroy(shell);
  } else {
    wl_proxy_destroy((struct wl_proxy*)shell);
  }
}

struct zwlr_layer_surface_v1* obar_layer_surface_create(struct zwlr_layer_shell_v1* shell,
                                                        struct wl_surface* surface,
                                                        struct wl_output* output, uint32_t layer,
                                                        const char* name_space) {
  return zwlr_layer_shell_v1_get_layer_surface(shell, surface, output, layer, name_space);
}

int obar_layer_surface_add_listener(struct zwlr_layer_surface_v1* surface,
                                    const struct obar_layer_surface_listener* listener,
                                    void* data) {
  return zwlr_layer_surface_v1_add_listener(
      surface, (const struct zwlr_layer_surface_v1_listener*)listener, data);
}

void obar_layer_surface_set_size(struct zwlr_layer_surface_v1* surface, uint32_t width,
                                 uint32_t height) {
  zwlr_layer_surface_v1_set_size(surface, width, height);
}

void obar_layer_surface_set_anchor(struct zwlr_layer_surface_v1* surface, uint32_t anchor) {
  zwlr_layer_surface_v1_set_anchor(surface, anchor);
}

void obar_layer_surface_set_exclusive_zone(struct zwlr_layer_surface_v1* surface, int32_t zone) {
  zwlr_layer_surface_v1_set_exclusive_zone(surface, zone);
}

void obar_layer_surface_set_keyboard_interactivity(struct zwlr_layer_surface_v1* surface,
                                                   uint32_t keyboard_interactivity) {
  zwlr_layer_surface_v1_set_keyboard_interactivity(surface, keyboard_interactivity);
}

void obar_layer_surface_ack_configure(struct zwlr_layer_surface_v1* surface, uint32_t serial) {
  zwlr_layer_surface_v1_ack_configure(surface, serial);
}

void obar_layer_surface_destroy(struct zwlr_layer_surface_v1* surface) {
  zwlr_layer_surface_v1_destroy(surface);
}
