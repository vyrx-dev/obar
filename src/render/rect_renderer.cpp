#include "render/rect_renderer.h"

#include <cstddef>
#include <cstdio>

namespace obar {

namespace {

constexpr const char* kVertexShader = R"(#version 300 es
layout(location = 0) in vec2 a_position;

uniform vec2 u_viewport;

void main() {
  vec2 ndc = vec2((a_position.x / u_viewport.x) * 2.0 - 1.0,
                  1.0 - (a_position.y / u_viewport.y) * 2.0);
  gl_Position = vec4(ndc, 0.0, 1.0);
}
)";

constexpr const char* kFragmentShader = R"(#version 300 es
precision mediump float;

uniform vec4 u_color;

out vec4 out_color;

void main() {
  out_color = u_color;
}
)";

} // namespace

RectRenderer::~RectRenderer() {
  destroy();
}

bool RectRenderer::initialize() {
  destroy();

  if (!shader_.build(kVertexShader, kFragmentShader)) {
    return false;
  }

  viewport_location_ = shader_.uniformLocation("u_viewport");
  color_location_ = shader_.uniformLocation("u_color");

  while (glGetError() != GL_NO_ERROR) {
  }
  glGenVertexArrays(1, &vao_);
  glGenBuffers(1, &vbo_);
  if (vao_ == 0 || vbo_ == 0) {
    std::fprintf(stderr, "obar: failed to create the rect vertex buffers\n");
    destroy();
    return false;
  }

  glBindVertexArray(vao_);
  glBindBuffer(GL_ARRAY_BUFFER, vbo_);
  glEnableVertexAttribArray(0);
  glVertexAttribPointer(0, 2, GL_FLOAT, GL_FALSE, 2 * sizeof(float), nullptr);
  glBindVertexArray(0);
  glBindBuffer(GL_ARRAY_BUFFER, 0);

  if (glGetError() != GL_NO_ERROR) {
    std::fprintf(stderr, "obar: GL error while creating the rect renderer\n");
    destroy();
    return false;
  }
  return true;
}

void RectRenderer::destroy() {
  if (vbo_ != 0) {
    glDeleteBuffers(1, &vbo_);
    vbo_ = 0;
  }
  if (vao_ != 0) {
    glDeleteVertexArrays(1, &vao_);
    vao_ = 0;
  }
  shader_.destroy();
  viewport_location_ = -1;
  color_location_ = -1;
}

void RectRenderer::draw(float x, float y, float width, float height, const Color& color,
                        int viewport_width, int viewport_height) {
  if (width <= 0.0F || height <= 0.0F || viewport_width <= 0 || viewport_height <= 0 ||
      !shader_.valid()) {
    return;
  }

  const float right = x + width;
  const float bottom = y + height;
  const float vertices[] = {
      x, y, right, y, right, bottom, x, y, right, bottom, x, bottom,
  };

  shader_.use();
  glUniform2f(viewport_location_, static_cast<float>(viewport_width),
              static_cast<float>(viewport_height));
  glUniform4f(color_location_, static_cast<float>(color.r) / 255.0F,
              static_cast<float>(color.g) / 255.0F, static_cast<float>(color.b) / 255.0F,
              static_cast<float>(color.a) / 255.0F);

  glBindVertexArray(vao_);
  glBindBuffer(GL_ARRAY_BUFFER, vbo_);
  glBufferData(GL_ARRAY_BUFFER, sizeof(vertices), vertices, GL_STREAM_DRAW);
  glDrawArrays(GL_TRIANGLES, 0, 6);
  glBindBuffer(GL_ARRAY_BUFFER, 0);
  glBindVertexArray(0);
  glUseProgram(0);
}

} // namespace obar
