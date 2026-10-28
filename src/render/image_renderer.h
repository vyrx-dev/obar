#pragma once

#include <cstdint>
#include <vector>

#include <GLES3/gl3.h>

#include "render/shader_program.h"

namespace obar {

// Minimal GLES3 renderer for straight RGBA icon data. Each draw uploads the
// supplied pixels, which is fine for the small number of tray icons.
class ImageRenderer {
public:
  ImageRenderer() = default;
  ~ImageRenderer();

  ImageRenderer(const ImageRenderer&) = delete;
  ImageRenderer& operator=(const ImageRenderer&) = delete;

  bool initialize();
  void destroy();

  void draw(const std::vector<std::uint8_t>& rgba, int width, int height, float x, float y,
            float draw_width, float draw_height, int viewport_width, int viewport_height);

private:
  ShaderProgram shader_;
  GLuint vao_ = 0;
  GLuint vbo_ = 0;
  GLuint texture_ = 0;
  GLint viewport_location_ = -1;
  GLint texture_location_ = -1;
};

} // namespace obar
