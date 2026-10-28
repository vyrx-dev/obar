#include "render/image_renderer.h"

#include <cstddef>
#include <cstdio>

namespace obar {

namespace {

constexpr const char* kVertexShader = R"(#version 300 es
layout(location = 0) in vec2 a_position;
layout(location = 1) in vec2 a_texcoord;

uniform vec2 u_viewport;

out vec2 v_texcoord;

void main() {
  vec2 ndc = vec2((a_position.x / u_viewport.x) * 2.0 - 1.0,
                  1.0 - (a_position.y / u_viewport.y) * 2.0);
  gl_Position = vec4(ndc, 0.0, 1.0);
  v_texcoord = a_texcoord;
}
)";

constexpr const char* kFragmentShader = R"(#version 300 es
precision mediump float;

uniform sampler2D u_texture;

in vec2 v_texcoord;

out vec4 out_color;

void main() {
  out_color = texture(u_texture, v_texcoord);
}
)";

} // namespace

ImageRenderer::~ImageRenderer() {
  destroy();
}

bool ImageRenderer::initialize() {
  destroy();

  if (!shader_.build(kVertexShader, kFragmentShader)) {
    return false;
  }

  viewport_location_ = shader_.uniformLocation("u_viewport");
  texture_location_ = shader_.uniformLocation("u_texture");

  while (glGetError() != GL_NO_ERROR) {
  }
  glGenVertexArrays(1, &vao_);
  glGenBuffers(1, &vbo_);
  glGenTextures(1, &texture_);
  if (vao_ == 0 || vbo_ == 0 || texture_ == 0) {
    std::fprintf(stderr, "obar: failed to create the image renderer resources\n");
    destroy();
    return false;
  }

  glBindVertexArray(vao_);
  glBindBuffer(GL_ARRAY_BUFFER, vbo_);
  glEnableVertexAttribArray(0);
  glVertexAttribPointer(0, 2, GL_FLOAT, GL_FALSE, 4 * sizeof(float), nullptr);
  glEnableVertexAttribArray(1);
  glVertexAttribPointer(1, 2, GL_FLOAT, GL_FALSE, 4 * sizeof(float),
                        reinterpret_cast<const void*>(2 * sizeof(float)));
  glBindVertexArray(0);
  glBindBuffer(GL_ARRAY_BUFFER, 0);

  glBindTexture(GL_TEXTURE_2D, texture_);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_NEAREST);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_NEAREST);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
  glBindTexture(GL_TEXTURE_2D, 0);

  if (glGetError() != GL_NO_ERROR) {
    std::fprintf(stderr, "obar: GL error while creating the image renderer\n");
    destroy();
    return false;
  }
  return true;
}

void ImageRenderer::destroy() {
  if (texture_ != 0) {
    glDeleteTextures(1, &texture_);
    texture_ = 0;
  }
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
  texture_location_ = -1;
}

void ImageRenderer::draw(const std::vector<std::uint8_t>& rgba, int width, int height, float x,
                         float y, float draw_width, float draw_height, int viewport_width,
                         int viewport_height) {
  if (rgba.empty() || width <= 0 || height <= 0 || draw_width <= 0.0F || draw_height <= 0.0F ||
      viewport_width <= 0 || viewport_height <= 0 || !shader_.valid() || texture_ == 0) {
    return;
  }
  if (rgba.size() < static_cast<std::size_t>(width) * height * 4U) {
    return;
  }

  const float right = x + draw_width;
  const float bottom = y + draw_height;
  const float vertices[] = {
      x, y, 0.0F, 0.0F, right, y,      1.0F, 0.0F, right, bottom, 1.0F, 1.0F,
      x, y, 0.0F, 0.0F, right, bottom, 1.0F, 1.0F, x,     bottom, 0.0F, 1.0F,
  };

  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, texture_);
  glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
  glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA, width, height, 0, GL_RGBA, GL_UNSIGNED_BYTE, rgba.data());

  shader_.use();
  glUniform2f(viewport_location_, static_cast<float>(viewport_width),
              static_cast<float>(viewport_height));
  glUniform1i(texture_location_, 0);

  glBindVertexArray(vao_);
  glBindBuffer(GL_ARRAY_BUFFER, vbo_);
  glBufferData(GL_ARRAY_BUFFER, sizeof(vertices), vertices, GL_STREAM_DRAW);
  glDrawArrays(GL_TRIANGLES, 0, 6);
  glBindBuffer(GL_ARRAY_BUFFER, 0);
  glBindVertexArray(0);
  glBindTexture(GL_TEXTURE_2D, 0);
  glUseProgram(0);
}

} // namespace obar
