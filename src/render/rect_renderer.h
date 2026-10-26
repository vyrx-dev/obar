#pragma once

#include <GLES3/gl3.h>

#include "render/shader_program.h"
#include "ui/color.h"

namespace obar {

class RectRenderer {
public:
  RectRenderer() = default;
  ~RectRenderer();

  RectRenderer(const RectRenderer&) = delete;
  RectRenderer& operator=(const RectRenderer&) = delete;

  bool initialize();
  void destroy();

  void draw(float x, float y, float width, float height, const Color& color, int viewport_width,
            int viewport_height);

private:
  ShaderProgram shader_;
  GLuint vao_ = 0;
  GLuint vbo_ = 0;
  GLint viewport_location_ = -1;
  GLint color_location_ = -1;
};

} // namespace obar
