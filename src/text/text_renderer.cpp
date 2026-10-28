#include "text/text_renderer.h"

#include <cmath>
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

in vec2 v_texcoord;

uniform sampler2D u_atlas;
uniform vec4 u_color;

out vec4 out_color;

void main() {
  float coverage = texture(u_atlas, v_texcoord).r;
  out_color = vec4(u_color.rgb, u_color.a * coverage);
}
)";

} // namespace

TextRenderer::~TextRenderer() {
  destroy();
}

bool TextRenderer::initialize(const std::string& family, int pixel_size, int weight) {
  destroy();

  if (!font_.load(family, pixel_size, weight)) {
    std::fprintf(stderr, "obar: failed to load the text font\n");
    return false;
  }
  if (!atlas_.initialize()) {
    std::fprintf(stderr, "obar: failed to initialize the glyph atlas\n");
    destroy();
    return false;
  }
  if (!shader_.build(kVertexShader, kFragmentShader)) {
    destroy();
    return false;
  }

  viewport_location_ = shader_.uniformLocation("u_viewport");
  color_location_ = shader_.uniformLocation("u_color");
  atlas_location_ = shader_.uniformLocation("u_atlas");

  while (glGetError() != GL_NO_ERROR) {
  }
  glGenVertexArrays(1, &vao_);
  glGenBuffers(1, &vbo_);
  if (vao_ == 0 || vbo_ == 0) {
    std::fprintf(stderr, "obar: failed to create the text vertex buffers\n");
    destroy();
    return false;
  }

  glBindVertexArray(vao_);
  glBindBuffer(GL_ARRAY_BUFFER, vbo_);
  glEnableVertexAttribArray(0);
  glVertexAttribPointer(0, 2, GL_FLOAT, GL_FALSE, sizeof(Vertex),
                        reinterpret_cast<const void*>(offsetof(Vertex, x)));
  glEnableVertexAttribArray(1);
  glVertexAttribPointer(1, 2, GL_FLOAT, GL_FALSE, sizeof(Vertex),
                        reinterpret_cast<const void*>(offsetof(Vertex, u)));
  glBindVertexArray(0);
  glBindBuffer(GL_ARRAY_BUFFER, 0);

  if (glGetError() != GL_NO_ERROR) {
    std::fprintf(stderr, "obar: GL error while creating the text renderer\n");
    destroy();
    return false;
  }
  return true;
}

void TextRenderer::destroy() {
  if (vbo_ != 0) {
    glDeleteBuffers(1, &vbo_);
    vbo_ = 0;
  }
  if (vao_ != 0) {
    glDeleteVertexArrays(1, &vao_);
    vao_ = 0;
  }
  shader_.destroy();
  atlas_.destroy();
  font_.destroy();
  vertices_.clear();
  viewport_location_ = -1;
  color_location_ = -1;
  atlas_location_ = -1;
}

std::vector<TextRenderer::ShapedGlyph> TextRenderer::shape(std::string_view text) const {
  std::vector<ShapedGlyph> result;
  if (text.empty() || !font_.valid()) {
    return result;
  }

  hb_buffer_t* buffer = hb_buffer_create();
  if (buffer == nullptr) {
    return result;
  }

  hb_buffer_add_utf8(buffer, text.data(), static_cast<int>(text.size()), 0, -1);
  hb_buffer_guess_segment_properties(buffer);
  hb_shape(font_.hbFont(), buffer, nullptr, 0);

  unsigned int glyph_count = 0;
  const hb_glyph_info_t* infos = hb_buffer_get_glyph_infos(buffer, &glyph_count);
  const hb_glyph_position_t* positions = hb_buffer_get_glyph_positions(buffer, &glyph_count);
  result.reserve(glyph_count);
  for (unsigned int i = 0; i < glyph_count; ++i) {
    result.push_back(ShapedGlyph{
        .glyph_id = infos[i].codepoint,
        .x_advance = static_cast<float>(positions[i].x_advance) / 64.0F,
        .x_offset = static_cast<float>(positions[i].x_offset) / 64.0F,
        .y_offset = static_cast<float>(positions[i].y_offset) / 64.0F,
    });
  }

  hb_buffer_destroy(buffer);
  return result;
}

float TextRenderer::measure(std::string_view text) const {
  float width = 0.0F;
  for (const ShapedGlyph& glyph : shape(text)) {
    width += glyph.x_advance;
  }
  return width;
}

float TextRenderer::lineHeight() const {
  return font_.ascent() - font_.descent();
}

float TextRenderer::verticallyCenteredBaseline(float surface_height) const {
  return surface_height * 0.5F + (font_.ascent() + font_.descent()) * 0.5F;
}

void TextRenderer::draw(std::string_view text, float x, float baseline, const Color& color,
                        int viewport_width, int viewport_height) {
  if (text.empty() || viewport_width <= 0 || viewport_height <= 0 || !shader_.valid()) {
    return;
  }

  const std::vector<ShapedGlyph> shaped = shape(text);
  if (shaped.empty()) {
    return;
  }

  std::uint32_t atlas_generation = atlas_.generation();
  for (int attempt = 0; attempt < 3; ++attempt) {
    vertices_.clear();
    float pen_x = x;
    bool recreated = false;
    for (const ShapedGlyph& shaped_glyph : shaped) {
      const Glyph glyph =
          atlas_.glyph(font_.face(), font_.hbFont(), shaped_glyph.glyph_id, font_.pixelSize());
      if (atlas_.generation() != atlas_generation) {
        atlas_generation = atlas_.generation();
        recreated = true;
        break;
      }
      if (glyph.has_bitmap && glyph.width > 0 && glyph.height > 0) {
        const float left =
            std::round(pen_x + shaped_glyph.x_offset + static_cast<float>(glyph.bitmap_left));
        const float top =
            std::round(baseline - shaped_glyph.y_offset - static_cast<float>(glyph.bitmap_top));
        const float right = left + static_cast<float>(glyph.width);
        const float bottom = top + static_cast<float>(glyph.height);

        vertices_.push_back(Vertex{.x = left, .y = top, .u = glyph.u0, .v = glyph.v0});
        vertices_.push_back(Vertex{.x = right, .y = top, .u = glyph.u1, .v = glyph.v0});
        vertices_.push_back(Vertex{.x = right, .y = bottom, .u = glyph.u1, .v = glyph.v1});
        vertices_.push_back(Vertex{.x = left, .y = top, .u = glyph.u0, .v = glyph.v0});
        vertices_.push_back(Vertex{.x = right, .y = bottom, .u = glyph.u1, .v = glyph.v1});
        vertices_.push_back(Vertex{.x = left, .y = bottom, .u = glyph.u0, .v = glyph.v1});
      }
      pen_x += shaped_glyph.x_advance;
    }
    if (!recreated) {
      break;
    }
  }

  if (vertices_.empty()) {
    return;
  }

  shader_.use();
  glUniform2f(viewport_location_, static_cast<float>(viewport_width),
              static_cast<float>(viewport_height));
  glUniform4f(color_location_, static_cast<float>(color.r) / 255.0F,
              static_cast<float>(color.g) / 255.0F, static_cast<float>(color.b) / 255.0F,
              static_cast<float>(color.a) / 255.0F);
  glUniform1i(atlas_location_, 0);

  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, atlas_.texture());

  glBindVertexArray(vao_);
  glBindBuffer(GL_ARRAY_BUFFER, vbo_);
  glBufferData(GL_ARRAY_BUFFER, static_cast<GLsizeiptr>(vertices_.size() * sizeof(Vertex)),
               vertices_.data(), GL_STREAM_DRAW);
  glDrawArrays(GL_TRIANGLES, 0, static_cast<GLsizei>(vertices_.size()));

  glBindBuffer(GL_ARRAY_BUFFER, 0);
  glBindVertexArray(0);
  glBindTexture(GL_TEXTURE_2D, 0);
  glUseProgram(0);
}

} // namespace obar
