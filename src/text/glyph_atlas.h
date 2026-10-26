#pragma once

#include <GLES3/gl3.h>
#include <ft2build.h>
#include <hb.h>

#include FT_FREETYPE_H

#include <cstdint>
#include <unordered_map>
#include <vector>

namespace obar {

struct Glyph {
  bool valid = false;
  bool has_bitmap = false;
  float u0 = 0.0F;
  float v0 = 0.0F;
  float u1 = 0.0F;
  float v1 = 0.0F;
  int bitmap_left = 0;
  int bitmap_top = 0;
  int width = 0;
  int height = 0;
  float advance = 0.0F;
};

class GlyphAtlas {
public:
  GlyphAtlas() = default;
  ~GlyphAtlas();

  GlyphAtlas(const GlyphAtlas&) = delete;
  GlyphAtlas& operator=(const GlyphAtlas&) = delete;

  bool initialize(int width = 1024, int height = 1024);
  void destroy();

  [[nodiscard]] Glyph glyph(FT_Face face, hb_font_t* font, std::uint32_t glyph_id, int pixel_size);

  [[nodiscard]] GLuint texture() const {
    return texture_;
  }
  [[nodiscard]] int width() const {
    return width_;
  }
  [[nodiscard]] int height() const {
    return height_;
  }
  [[nodiscard]] std::uint32_t generation() const {
    return generation_;
  }

private:
  bool createTexture();
  bool recreate();
  bool pack(int width, int height, int& x, int& y);
  void upload(int x, int y, int width, int height, const FT_Bitmap& bitmap);

  GLuint texture_ = 0;
  int width_ = 0;
  int height_ = 0;
  int shelf_x_ = 0;
  int shelf_y_ = 0;
  int shelf_height_ = 0;
  std::uint32_t generation_ = 0;
  std::unordered_map<std::uint64_t, Glyph> cache_;
  std::vector<std::uint8_t> upload_buffer_;
};

} // namespace obar
