#include "text/font.h"

#include <fontconfig/fontconfig.h>
#include <hb-ft.h>

#include <algorithm>
#include <cctype>
#include <cstdio>
#include <cstring>

namespace obar {

namespace {

bool sameFamily(const std::string& requested, const std::string& resolved) {
  if (requested.size() != resolved.size()) {
    return false;
  }
  return std::equal(requested.begin(), requested.end(), resolved.begin(), [](char a, char b) {
    return std::tolower(static_cast<unsigned char>(a)) ==
           std::tolower(static_cast<unsigned char>(b));
  });
}

} // namespace

int fontconfigWeight(int open_type_weight) {
  if (open_type_weight <= 0) {
    open_type_weight = 400;
  }
  return FcWeightFromOpenType(open_type_weight);
}

Font::~Font() {
  destroy();
}

bool Font::load(const std::string& family, int pixel_size, int weight) {
  destroy();

  if (pixel_size <= 0) {
    std::fprintf(stderr, "obar: invalid font pixel size %d\n", pixel_size);
    return false;
  }
  if (FT_Init_FreeType(&library_) != 0) {
    std::fprintf(stderr, "obar: FT_Init_FreeType failed\n");
    return false;
  }

  const int fc_weight = fontconfigWeight(weight);
  std::string file;
  int index = 0;
  std::string resolved;
  std::string resolved_style;
  bool found = resolve(family, pixel_size, fc_weight, file, index, resolved, resolved_style);

  if (found && !sameFamily(family, resolved) && !sameFamily(family, "Sans Serif")) {
    std::fprintf(stderr, "obar: font '%s' resolved to '%s'; trying 'Sans Serif' fallback\n",
                 family.c_str(), resolved.c_str());
    std::string fallback_file;
    int fallback_index = 0;
    std::string fallback_resolved;
    std::string fallback_style;
    if (resolve("Sans Serif", pixel_size, fc_weight, fallback_file, fallback_index,
                fallback_resolved, fallback_style)) {
      file = std::move(fallback_file);
      index = fallback_index;
      resolved = std::move(fallback_resolved);
      resolved_style = std::move(fallback_style);
      found = true;
    }
  } else if (!found) {
    std::fprintf(stderr, "obar: font '%s' was not found; trying 'Sans Serif'\n", family.c_str());
    found = resolve("Sans Serif", pixel_size, fc_weight, file, index, resolved, resolved_style);
  }

  if (!found || !loadFace(file, index, pixel_size)) {
    std::fprintf(stderr, "obar: failed to load font '%s'\n", resolved.c_str());
    destroy();
    return false;
  }

  hb_font_ = hb_ft_font_create_referenced(face_);
  if (hb_font_ == nullptr) {
    std::fprintf(stderr, "obar: hb_ft_font_create_referenced failed\n");
    destroy();
    return false;
  }
  hb_font_set_scale(hb_font_, pixel_size * 64, pixel_size * 64);
  hb_ft_font_set_load_flags(hb_font_, FT_LOAD_DEFAULT | FT_LOAD_TARGET_NORMAL);

  pixel_size_ = pixel_size;
  resolved_family_ = std::move(resolved);
  ascent_ = static_cast<float>(face_->size->metrics.ascender) / 64.0F;
  descent_ = static_cast<float>(face_->size->metrics.descender) / 64.0F;

  std::fprintf(stderr,
               "obar: text font resolved: %s (%s) at %dpx; requested weight %d, fontconfig "
               "weight %d\n",
               resolved_family_.c_str(),
               resolved_style.empty() ? "unknown" : resolved_style.c_str(), pixel_size, weight,
               fc_weight);
  return true;
}

void Font::destroy() {
  if (hb_font_ != nullptr) {
    hb_font_destroy(hb_font_);
    hb_font_ = nullptr;
  }
  if (face_ != nullptr) {
    FT_Done_Face(face_);
    face_ = nullptr;
  }
  if (library_ != nullptr) {
    FT_Done_FreeType(library_);
    library_ = nullptr;
  }
  pixel_size_ = 0;
  resolved_family_.clear();
  ascent_ = 0.0F;
  descent_ = 0.0F;
}

bool Font::resolve(const std::string& family, int pixel_size, int fontconfig_weight,
                   std::string& file, int& index, std::string& resolved_family,
                   std::string& resolved_style) const {
  FcPattern* pattern = FcPatternCreate();
  if (pattern == nullptr) {
    return false;
  }

  FcPatternAddString(pattern, FC_FAMILY, reinterpret_cast<const FcChar8*>(family.c_str()));
  FcPatternAddDouble(pattern, FC_PIXEL_SIZE, static_cast<double>(pixel_size));
  FcPatternAddInteger(pattern, FC_WEIGHT, fontconfig_weight);
  FcConfigSubstitute(nullptr, pattern, FcMatchPattern);
  FcDefaultSubstitute(pattern);

  FcResult result = FcResultNoMatch;
  FcPattern* match = FcFontMatch(nullptr, pattern, &result);
  FcPatternDestroy(pattern);
  if (match == nullptr) {
    return false;
  }

  FcChar8* matched_file = nullptr;
  FcChar8* matched_family = nullptr;
  FcChar8* matched_style = nullptr;
  int matched_index = 0;
  const bool ok = FcPatternGetString(match, FC_FILE, 0, &matched_file) == FcResultMatch &&
                  matched_file != nullptr;
  if (ok) {
    FcPatternGetString(match, FC_FAMILY, 0, &matched_family);
    FcPatternGetString(match, FC_STYLE, 0, &matched_style);
    FcPatternGetInteger(match, FC_INDEX, 0, &matched_index);
    file = reinterpret_cast<const char*>(matched_file);
    index = matched_index;
    resolved_family =
        matched_family != nullptr ? reinterpret_cast<const char*>(matched_family) : family;
    resolved_style = matched_style != nullptr ? reinterpret_cast<const char*>(matched_style) : "";
  }

  FcPatternDestroy(match);
  return ok;
}

bool Font::loadFace(const std::string& file, int index, int pixel_size) {
  if (FT_New_Face(library_, file.c_str(), index, &face_) != 0) {
    std::fprintf(stderr, "obar: FT_New_Face failed for '%s'\n", file.c_str());
    face_ = nullptr;
    return false;
  }

  if (FT_Set_Pixel_Sizes(face_, 0, static_cast<FT_UInt>(pixel_size)) != 0) {
    std::fprintf(stderr, "obar: FT_Set_Pixel_Sizes failed for '%s'\n", file.c_str());
    return false;
  }

  FT_Select_Charmap(face_, FT_ENCODING_UNICODE);
  return true;
}

} // namespace obar
