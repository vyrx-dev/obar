#include "text/glyph_atlas.h"

#include <algorithm>
#include <cstdio>
#include <cstring>

namespace obar {

namespace {
constexpr int kPadding = 1;
constexpr std::uint32_t kPixelSizeShift = 32;

std::uint64_t cacheKey(std::uint32_t glyph_id, int pixel_size) {
  return (static_cast<std::uint64_t>(glyph_id) << kPixelSizeShift) |
         static_cast<std::uint32_t>(pixel_size);
}
} // namespace

GlyphAtlas::~GlyphAtlas() {
  destroy();
}

bool GlyphAtlas::initialize(int width, int height) {
  destroy();
  if (width <= 0 || height <= 0) {
    return false;
  }
  width_ = width;
  height_ = height;
  shelf_x_ = kPadding;
  shelf_y_ = kPadding;
  shelf_height_ = 0;
  return createTexture();
}

void GlyphAtlas::destroy() {
  if (texture_ != 0) {
    glDeleteTextures(1, &texture_);
    texture_ = 0;
  }
  cache_.clear();
  upload_buffer_.clear();
  width_ = 0;
  height_ = 0;
  shelf_x_ = 0;
  shelf_y_ = 0;
  shelf_height_ = 0;
}

bool GlyphAtlas::createTexture() {
  while (glGetError() != GL_NO_ERROR) {
  }
  glGenTextures(1, &texture_);
  if (texture_ == 0) {
    std::fprintf(stderr, "obar: glGenTextures failed for the glyph atlas\n");
    return false;
  }

  glBindTexture(GL_TEXTURE_2D, texture_);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_NEAREST);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_NEAREST);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
  glTexImage2D(GL_TEXTURE_2D, 0, GL_R8, width_, height_, 0, GL_RED, GL_UNSIGNED_BYTE, nullptr);
  glBindTexture(GL_TEXTURE_2D, 0);

  if (glGetError() != GL_NO_ERROR) {
    std::fprintf(stderr, "obar: failed to allocate the glyph atlas texture\n");
    glDeleteTextures(1, &texture_);
    texture_ = 0;
    return false;
  }
  return true;
}

bool GlyphAtlas::recreate() {
  if (texture_ != 0) {
    glDeleteTextures(1, &texture_);
    texture_ = 0;
  }
  cache_.clear();
  shelf_x_ = kPadding;
  shelf_y_ = kPadding;
  shelf_height_ = 0;
  ++generation_;
  return createTexture();
}

bool GlyphAtlas::pack(int width, int height, int& x, int& y) {
  if (width + 2 * kPadding > width_ || height + 2 * kPadding > height_) {
    return false;
  }

  if (shelf_x_ + width + kPadding > width_) {
    shelf_y_ += shelf_height_ + kPadding;
    shelf_x_ = kPadding;
    shelf_height_ = 0;
  }
  if (shelf_y_ + height + kPadding > height_) {
    return false;
  }

  x = shelf_x_;
  y = shelf_y_;
  shelf_x_ += width + kPadding;
  shelf_height_ = std::max(shelf_height_, height);
  return true;
}

void GlyphAtlas::upload(int x, int y, int width, int height, const FT_Bitmap& bitmap) {
  upload_buffer_.resize(static_cast<std::size_t>(width) * static_cast<std::size_t>(height));
  for (int row = 0; row < height; ++row) {
    std::memcpy(upload_buffer_.data() + static_cast<std::size_t>(row) * width,
                bitmap.buffer + static_cast<std::size_t>(row) * bitmap.pitch,
                static_cast<std::size_t>(width));
  }

  glBindTexture(GL_TEXTURE_2D, texture_);
  glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
  glTexSubImage2D(GL_TEXTURE_2D, 0, x, y, width, height, GL_RED, GL_UNSIGNED_BYTE,
                  upload_buffer_.data());
  glPixelStorei(GL_UNPACK_ALIGNMENT, 4);
  glBindTexture(GL_TEXTURE_2D, 0);
}

Glyph GlyphAtlas::glyph(FT_Face face, hb_font_t* font, std::uint32_t glyph_id, int pixel_size) {
  const std::uint64_t key = cacheKey(glyph_id, pixel_size);
  if (const auto it = cache_.find(key); it != cache_.end()) {
    return it->second;
  }

  Glyph glyph;
  glyph.valid = true;
  glyph.advance = static_cast<float>(hb_font_get_glyph_h_advance(font, glyph_id)) / 64.0F;

  if (FT_Load_Glyph(face, glyph_id, FT_LOAD_RENDER | FT_LOAD_TARGET_NORMAL) != 0) {
    cache_.emplace(key, glyph);
    return glyph;
  }

  const FT_GlyphSlot slot = face->glyph;
  if (slot->format != FT_GLYPH_FORMAT_BITMAP || (slot->bitmap.pixel_mode != FT_PIXEL_MODE_GRAY &&
                                                 slot->bitmap.pixel_mode != FT_PIXEL_MODE_MONO)) {
    std::fprintf(stderr, "obar: skipping unsupported glyph %u bitmap format\n", glyph_id);
    cache_.emplace(key, glyph);
    return glyph;
  }

  glyph.bitmap_left = slot->bitmap_left;
  glyph.bitmap_top = slot->bitmap_top;
  glyph.width = static_cast<int>(slot->bitmap.width);
  glyph.height = static_cast<int>(slot->bitmap.rows);

  if (glyph.width > 0 && glyph.height > 0) {
    if (glyph.width + 2 * kPadding > width_ || glyph.height + 2 * kPadding > height_) {
      std::fprintf(stderr, "obar: glyph %u (%dx%d) is larger than the glyph atlas\n", glyph_id,
                   glyph.width, glyph.height);
      cache_.emplace(key, glyph);
      return glyph;
    }

    int x = 0;
    int y = 0;
    if (!pack(glyph.width, glyph.height, x, y)) {
      std::fprintf(stderr, "obar: glyph atlas full; recreating and clearing the cache\n");
      if (!recreate() || !pack(glyph.width, glyph.height, x, y)) {
        std::fprintf(stderr, "obar: failed to place glyph %u after recreating the atlas\n",
                     glyph_id);
        cache_.emplace(key, glyph);
        return glyph;
      }
    }

    if (slot->bitmap.pixel_mode == FT_PIXEL_MODE_MONO) {
      upload_buffer_.resize(static_cast<std::size_t>(glyph.width) * glyph.height);
      for (int row = 0; row < glyph.height; ++row) {
        const unsigned char* source =
            slot->bitmap.buffer + static_cast<std::size_t>(row) * slot->bitmap.pitch;
        for (int col = 0; col < glyph.width; ++col) {
          const unsigned char bit = (source[col / 8] >> (7 - (col % 8))) & 1U;
          upload_buffer_[static_cast<std::size_t>(row) * glyph.width + col] = bit != 0 ? 255 : 0;
        }
      }
      glBindTexture(GL_TEXTURE_2D, texture_);
      glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
      glTexSubImage2D(GL_TEXTURE_2D, 0, x, y, glyph.width, glyph.height, GL_RED, GL_UNSIGNED_BYTE,
                      upload_buffer_.data());
      glPixelStorei(GL_UNPACK_ALIGNMENT, 4);
      glBindTexture(GL_TEXTURE_2D, 0);
    } else {
      upload(x, y, glyph.width, glyph.height, slot->bitmap);
    }

    glyph.u0 = static_cast<float>(x) / static_cast<float>(width_);
    glyph.v0 = static_cast<float>(y) / static_cast<float>(height_);
    glyph.u1 = static_cast<float>(x + glyph.width) / static_cast<float>(width_);
    glyph.v1 = static_cast<float>(y + glyph.height) / static_cast<float>(height_);
    glyph.has_bitmap = true;
  }

  cache_.emplace(key, glyph);
  return glyph;
}

} // namespace obar
