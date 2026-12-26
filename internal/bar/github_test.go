package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/theme"
)

func drawGitHubTestBar(t *testing.T, count int, ok, visible bool) *Bar {
	t.Helper()
	b := &Bar{scale: 1, faces: barTestFaces(t), niri: &niri.Client{}}
	b.SetLayout(fullLayout())
	b.githubUnread = func() (int, bool, bool) { return count, ok, visible }
	width := int32(1920)
	height := int32(theme.BarHeight)
	b.draw(make([]byte, width*height*4), width, height, width*4, 1)
	return b
}

func TestGitHubModuleSitsBetweenAIAndWiFi(t *testing.T) {
	b := drawGitHubTestBar(t, 3, true, true)
	_, aiRight := unpackBox(b.box(ModuleAI).Load())
	githubLeft, githubRight := unpackBox(b.box(ModuleGitHub).Load())
	wifiLeft, _ := unpackBox(b.box(ModuleWiFi).Load())
	if githubRight <= githubLeft {
		t.Fatal("the GitHub module drew no box")
	}
	if aiRight != githubLeft {
		t.Fatalf("AI box right %d does not meet GitHub left %d", aiRight, githubLeft)
	}
	if githubRight != wifiLeft {
		t.Fatalf("GitHub box right %d does not meet Wi-Fi left %d", githubRight, wifiLeft)
	}

	mid := githubLeft + (githubRight-githubLeft)/2
	if !b.GitHubContains(mid, 10) {
		t.Fatal("the GitHub module does not contain its own centre")
	}
	if b.DragAllowed(mid, 10) {
		t.Fatal("a press on the GitHub module would start a bar drag")
	}
}

func TestHiddenGitHubLeavesNoSlot(t *testing.T) {
	b := drawGitHubTestBar(t, 0, false, false)
	if left, right := unpackBox(b.box(ModuleGitHub).Load()); right > left {
		t.Fatalf("hidden GitHub drew a box %d..%d", left, right)
	}
	_, aiRight := unpackBox(b.box(ModuleAI).Load())
	wifiLeft, _ := unpackBox(b.box(ModuleWiFi).Load())
	if aiRight != wifiLeft {
		t.Fatalf("hidden GitHub left a gap: AI right %d, Wi-Fi left %d", aiRight, wifiLeft)
	}
}
