#pragma once

#include <ft2build.h>
#include <hb.h>

#include FT_FREETYPE_H

#include <string>

namespace obar {

class Font {
public:
  Font() = default;
  ~Font();

  Font(const Font&) = delete;
  Font& operator=(const Font&) = delete;

  bool load(const std::string& family, int pixel_size, int weight = 400);
  void destroy();

  [[nodiscard]] bool valid() const {
    return face_ != nullptr && hb_font_ != nullptr;
  }
  [[nodiscard]] FT_Face face() const {
    return face_;
  }
  [[nodiscard]] hb_font_t* hbFont() const {
    return hb_font_;
  }
  [[nodiscard]] int pixelSize() const {
    return pixel_size_;
  }
  [[nodiscard]] const std::string& family() const {
    return resolved_family_;
  }
  [[nodiscard]] float ascent() const {
    return ascent_;
  }
  [[nodiscard]] float descent() const {
    return descent_;
  }

private:
  bool resolve(const std::string& family, int pixel_size, int fontconfig_weight, std::string& file,
               int& index, std::string& resolved_family, std::string& resolved_style) const;
  bool loadFace(const std::string& file, int index, int pixel_size);

  FT_Library library_ = nullptr;
  FT_Face face_ = nullptr;
  hb_font_t* hb_font_ = nullptr;
  int pixel_size_ = 0;
  std::string resolved_family_;
  float ascent_ = 0.0F;
  float descent_ = 0.0F;
};

// Maps a CSS/OpenType weight (100..900) to the Fontconfig FC_WEIGHT scale.
// Fontconfig does not use the CSS numbers directly: for example CSS/OpenType
// 600 is FC_WEIGHT_SEMIBOLD (180), while the raw value 600 matches Inter Black.
[[nodiscard]] int fontconfigWeight(int open_type_weight);

} // namespace obar
