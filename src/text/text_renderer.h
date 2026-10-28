#pragma once

#include <GLES3/gl3.h>

#include <cstdint>
#include <string>
#include <string_view>
#include <vector>

#include "render/shader_program.h"
#include "text/font.h"
#include "text/glyph_atlas.h"
#include "ui/color.h"

namespace obar {

class TextRenderer {
public:
  TextRenderer() = default;
  ~TextRenderer();

  TextRenderer(const TextRenderer&) = delete;
  TextRenderer& operator=(const TextRenderer&) = delete;

  bool initialize(const std::string& family, int pixel_size, int weight = 400);
  void destroy();

  void draw(std::string_view text, float x, float baseline, const Color& color, int viewport_width,
            int viewport_height);

  [[nodiscard]] float measure(std::string_view text) const;
  [[nodiscard]] float lineHeight() const;
  [[nodiscard]] float verticallyCenteredBaseline(float surface_height) const;
  [[nodiscard]] const std::string& family() const {
    return font_.family();
  }

private:
  struct ShapedGlyph {
    std::uint32_t glyph_id = 0;
    float x_advance = 0.0F;
    float x_offset = 0.0F;
    float y_offset = 0.0F;
  };

  struct Vertex {
    float x;
    float y;
    float u;
    float v;
  };

  std::vector<ShapedGlyph> shape(std::string_view text) const;

  Font font_;
  GlyphAtlas atlas_;
  ShaderProgram shader_;
  GLuint vao_ = 0;
  GLuint vbo_ = 0;
  GLint viewport_location_ = -1;
  GLint color_location_ = -1;
  GLint atlas_location_ = -1;
  std::vector<Vertex> vertices_;
};

} // namespace obar
