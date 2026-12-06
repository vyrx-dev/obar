package theme

import "testing"

// TestWorkspacePaletteIsPureNeutral pins the unified obsidian / graphite
// workspace family: R, G and B stay equal while the three states keep a clear
// contrast ladder.
func TestWorkspacePaletteIsPureNeutral(t *testing.T) {
	tokens := map[string]struct{ r, g, b byte }{
		"active background":    {WorkspaceActiveBackground.R, WorkspaceActiveBackground.G, WorkspaceActiveBackground.B},
		"active foreground":    {WorkspaceActiveForeground.R, WorkspaceActiveForeground.G, WorkspaceActiveForeground.B},
		"unfocused background": {WorkspaceUnfocusedBackground.R, WorkspaceUnfocusedBackground.G, WorkspaceUnfocusedBackground.B},
		"unfocused foreground": {WorkspaceUnfocusedForeground.R, WorkspaceUnfocusedForeground.G, WorkspaceUnfocusedForeground.B},
		"inactive foreground":  {WorkspaceInactiveForeground.R, WorkspaceInactiveForeground.G, WorkspaceInactiveForeground.B},
	}
	for name, token := range tokens {
		if token.r != token.g || token.g != token.b {
			t.Fatalf("%s = (%#x, %#x, %#x), want R == G == B", name, token.r, token.g, token.b)
		}
	}
	if WorkspaceActiveBackground.R <= WorkspaceUnfocusedBackground.R {
		t.Fatal("active workspace background is not brighter than the unfocused block")
	}
	if WorkspaceUnfocusedBackground.R <= BarBackground.R {
		t.Fatal("unfocused workspace background does not lift off the bar surface")
	}
	if WorkspaceActiveForeground.R <= WorkspaceUnfocusedForeground.R ||
		WorkspaceUnfocusedForeground.R <= WorkspaceInactiveForeground.R {
		t.Fatal("workspace foreground contrast ladder is not active > unfocused > inactive")
	}
	if WorkspaceUrgentForeground != DangerForeground {
		t.Fatal("urgent workspace no longer reuses the danger tone")
	}
}
