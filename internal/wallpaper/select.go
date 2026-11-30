package wallpaper

// ChooseIndex resolves next, prev or random against the sorted paths. next and
// prev wrap, and an unknown current starts at the first or last file. random
// never repeats current while another file exists; randomIntN is injected so
// tests can pin the draw.
func ChooseIndex(paths []string, current, command string, randomIntN func(int) int) (int, bool) {
	if len(paths) == 0 {
		return 0, false
	}
	currentIndex := indexOf(paths, current)
	switch command {
	case "next":
		if currentIndex >= 0 {
			return (currentIndex + 1) % len(paths), true
		}
		return 0, true
	case "prev":
		if currentIndex >= 0 {
			return (currentIndex - 1 + len(paths)) % len(paths), true
		}
		return len(paths) - 1, true
	case "random":
		if len(paths) == 1 {
			return 0, true
		}
		if currentIndex < 0 {
			return randomIntN(len(paths)), true
		}
		index := randomIntN(len(paths) - 1)
		if index >= currentIndex {
			index++
		}
		return index, true
	}
	return 0, false
}

func indexOf(paths []string, target string) int {
	if target == "" {
		return -1
	}
	for index, path := range paths {
		if path == target {
			return index
		}
	}
	return -1
}
