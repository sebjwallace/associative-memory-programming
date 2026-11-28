package amt

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

func shapedVolume(t *testing.T, name string, shape ...int) *value.Volume {
	t.Helper()
	density, _ := value.NewPercent("50")
	var places []value.Int
	for _, along := range shape {
		places = append(places, value.NewIntFromGo(along))
	}
	volume, problem := value.NewShapedVolume(places, density, density)
	if problem != nil {
		t.Fatal(problem)
	}
	volume.Name = name
	return volume
}

func TestATwoDimensionalVolumeIsDrawnAtItsShape(t *testing.T) {
	table := shapedVolume(t, "table", 6, 4)
	// A diagonal: (1,1), (2,2), (3,3), (4,4), which are indexes 1, 8, 15, 22.
	diagonal := testCells(t, table, 1, 8, 15, 22)
	dots := picture("diagonal", table, diagonal, 40, 20, dotLook, 1)
	text := strings.Join(dots, "\n")
	for _, expected := range []string{"1 ● · · · · · ", "2 · ● · · · · ", "3 · · ● · · · ", "4 · · · ● · · ", "6 across, 4 down"} {
		if !strings.Contains(text, expected) {
			t.Errorf("the dots should show the diagonal in a 6 by 4 grid, rows numbered down the side; missing %q:\n%s", expected, text)
		}
	}
	pixels := strings.Join(picture("diagonal", table, diagonal, 40, 20, pixelLook, 1), "\n")
	// Rows 1 and 2 share the first line, 3 and 4 the second.
	if !strings.Contains(pixels, "1 ▀▄    ") || !strings.Contains(pixels, "3   ▀▄  ") {
		t.Errorf("as pixels, the 6 by 4 grid should take 6 columns and 2 lines:\n%s", pixels)
	}
}

func TestAThreeDimensionalVolumeIsDrawnALayerAtATime(t *testing.T) {
	bowl := shapedVolume(t, "bowl", 3, 2, 4)
	// One cell on layer 1, at (1,1), and one on layer 3, at (3,2): 1 and 2*6+6 = 18.
	cells := testCells(t, bowl, 1, 18)
	first := strings.Join(picture("bowl_cells", bowl, cells, 40, 20, dotLook, 1), "\n")
	if !strings.Contains(first, "1 ● · · ") || !strings.Contains(first, "2 · · · ") || !strings.Contains(first, "layer 1 of 4 deep") {
		t.Errorf("layer 1 should show only its own cell:\n%s", first)
	}
	third := strings.Join(picture("bowl_cells", bowl, cells, 40, 20, dotLook, 3), "\n")
	if !strings.Contains(third, "1 · · · ") || !strings.Contains(third, "2 · · ● ") || !strings.Contains(third, "layer 3 of 4 deep") {
		t.Errorf("layer 3 should show only its own cell:\n%s", third)
	}
	beyond := strings.Join(picture("bowl_cells", bowl, cells, 40, 20, dotLook, 9), "\n")
	if !strings.Contains(beyond, "layer 4 of 4 deep") {
		t.Errorf("a layer past the last should show the last:\n%s", beyond)
	}
}

func TestAShapeTooBigToDrawSaysHowMuchIsShown(t *testing.T) {
	wide := shapedVolume(t, "wide", 200, 100)
	text := strings.Join(picture("wide", wide, nil, 50, 20, pixelLook, 1), "\n")
	if !strings.Contains(text, "46 by 30 of it fit here") {
		t.Errorf("a shape wider and taller than the room should say how much of it is drawn:\n%s", text)
	}
}

func TestLayerKeysMoveThroughAThreeDimensionalVolume(t *testing.T) {
	editor := openEditor(t, "let bowl: Volume = Volume(shape: [3, 2, 4], density: 50%)\nlet bottom: CellSet[bowl] = bowl.at(1, 1, 1)\n")
	editor.Update(windowSize(110, 34))
	press(editor, ":run", "<enter>", "<tab>")
	expectInView(t, editor, "layer 1 of 4 deep")
	press(editor, "]]")
	expectInView(t, editor, "layer 3 of 4 deep")
	press(editor, "]]]")
	expectInView(t, editor, "layer 4 of 4 deep")
	press(editor, "[")
	expectInView(t, editor, "layer 3 of 4 deep")
}

func TestLayerKeysExplainThemselvesElsewhere(t *testing.T) {
	editor := openEditor(t, "let fruit: Volume = Volume(size: 16, density: 25%)\n")
	press(editor, ":run", "<enter>", "<tab>", "]")
	if !strings.Contains(editor.message, "volume with three dimensions") {
		t.Errorf("[ and ] on a volume without layers should explain, got %q", editor.message)
	}
}
