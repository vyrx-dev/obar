package render

import (
	_ "embed"
	"strings"
)

// Strings keep the font data in read-only storage. Only the memory-face
// path takes a pointer to the bytes.
//
//go:embed fonts/ObarSans-Regular.ttf
var regularFont string

//go:embed fonts/ObarSans-SemiBold.ttf
var semiboldFont string

//go:embed fonts/ObarIcons-SemiBold.ttf
var iconFont string

func bundledFont(pattern string) string {
	family, _, _ := strings.Cut(strings.ToLower(pattern), ":")
	switch family {
	case "inter":
		if semibold(pattern) {
			return semiboldFont
		}
		return regularFont
	case "caskaydiacove nerd font":
		return iconFont
	}
	return ""
}

func semibold(pattern string) bool {
	p := strings.ToLower(pattern)
	return strings.Contains(p, "weight=semibold") || strings.Contains(p, "style=semibold")
}
