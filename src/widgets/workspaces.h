#pragma once

#include <vector>

#include "services/compositor/workspace.h"

namespace obar {

struct BarConfig;
class RectRenderer;
class TextRenderer;

void drawWorkspaces(const std::vector<Workspace>& workspaces, TextRenderer& text,
                    RectRenderer& rect, const BarConfig& config, int viewport_width,
                    int viewport_height);

} // namespace obar
