#pragma once

namespace obar {

struct BarConfig;
struct NetworkSnapshot;
class TextRenderer;

class NetworkWidget {
public:
  void draw(const NetworkSnapshot& snapshot, TextRenderer& text, const BarConfig& config,
            int viewport_width, int viewport_height) const;
};

} // namespace obar
