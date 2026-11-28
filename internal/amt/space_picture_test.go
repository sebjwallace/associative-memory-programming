package amt

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

func testSpace(t *testing.T, name string, capacity int, palette string, shape ...int) *value.Space {
	t.Helper()
	var places []value.Int
	for _, along := range shape {
		places = append(places, value.NewIntFromGo(along))
	}
	var entries *value.Palette
	if palette != "" {
		made, problem := value.NewPalette(palette)
		if problem != nil {
			t.Fatal(problem)
		}
		entries = made
	}
	space, problem := value.NewSpace(places, value.NewIntFromGo(capacity), entries, value.NewIntFromGo(0), value.NewIntFromGo(1))
	if problem != nil {
		t.Fatal(problem)
	}
	space.Name = name
	return space
}

// written gives the cell set of words written into a space with a palette:
// each line of text along a row, from the left, one character to a point.
func written(t *testing.T, space *value.Space, rows ...string) *value.CellSet {
	t.Helper()
	var indexes []value.Int
	for row, text := range rows {
		for column, character := range []rune(text) {
			if character == '.' {
				continue // nothing written here
			}
			position, found := space.Palette.Position(string(character))
			if !found {
				t.Fatalf("%q is not in the palette", character)
			}
			point := row*space.Shape[0] + column + 1
			indexes = append(indexes, value.NewIntFromGo(space.Cell(point, position)))
		}
	}
	cells, problem := value.NewCellSet(space, indexes)
	if problem != nil {
		t.Fatal(problem)
	}
	return &cells
}

func TestAPageIsDrawnAsItsText(t *testing.T) {
	page := testSpace(t, "page", 0, "abcdefghijklmnopqrstuvwxyz ", 12, 3)
	text := strings.Join(picture(drawing{title: "note", marks: "in note", holder: page, cells: written(t, page, "hello world", "..an apple")}, 40, 20, pixelLook, 1), "\n")
	for _, expected := range []string{"1 hello world·", "2 ··an apple··", "3 ············", "12 across, 3 down",
		"19 of 972 cells of page, at 19 points", "· empty  ◆ several values"} {
		if !strings.Contains(text, expected) {
			t.Errorf("the page should read as its text, showing %q:\n%s", expected, text)
		}
	}
}

func TestSeveralValuesAtAPointAreNeverShownAsOne(t *testing.T) {
	page := testSpace(t, "page", 0, "ab", 3, 1)
	// Point 1 holds "a"; point 2 holds both "a" and "b"; point 3 is empty.
	cells, _ := value.NewCellSet(page, []value.Int{value.NewIntFromGo(1), value.NewIntFromGo(3), value.NewIntFromGo(4)})
	text := strings.Join(picture(drawing{title: "both", marks: "in both", holder: page, cells: &cells}, 40, 20, pixelLook, 1), "\n")
	if !strings.Contains(text, "1 a◆·") {
		t.Errorf("a point holding two values should be marked, not drawn as either:\n%s", text)
	}
	if !strings.Contains(text, "1 point holds more values than its density lets be active at once") {
		t.Errorf("the picture should say a point holds more than its density allows:\n%s", text)
	}
}

func TestValuesWithoutAPaletteAreDrawnByPosition(t *testing.T) {
	automaton := testSpace(t, "automaton", 2, "", 4, 1)
	// Point 1 holds value 1, point 2 value 2.
	cells, _ := value.NewCellSet(automaton, []value.Int{value.NewIntFromGo(1), value.NewIntFromGo(4)})
	text := strings.Join(picture(drawing{title: "state", marks: "in state", holder: automaton, cells: &cells}, 40, 20, pixelLook, 1), "\n")
	if !strings.Contains(text, "1 12··") || !strings.Contains(text, "values by position, 1 to 2") {
		t.Errorf("without a palette, values are drawn by position:\n%s", text)
	}
}

func TestAGridOfSingleCellsIsDrawnAsPixels(t *testing.T) {
	grid := testSpace(t, "grid", 1, "", 6, 4)
	// A diagonal: (1,1), (2,2), (3,3), (4,4), which are points 1, 8, 15, 22.
	diagonal, _ := value.NewCellSet(grid, []value.Int{value.NewIntFromGo(1), value.NewIntFromGo(8), value.NewIntFromGo(15), value.NewIntFromGo(22)})
	dots := strings.Join(picture(drawing{title: "diagonal", marks: "in diagonal", holder: grid, cells: &diagonal}, 40, 20, dotLook, 1), "\n")
	for _, expected := range []string{"1 ● · · · · · ", "2 · ● · · · · ", "3 · · ● · · · ", "4 · · · ● · · ", "6 across, 4 down"} {
		if !strings.Contains(dots, expected) {
			t.Errorf("the dots should show the diagonal in a 6 by 4 grid; missing %q:\n%s", expected, dots)
		}
	}
	pixels := strings.Join(picture(drawing{title: "diagonal", marks: "in diagonal", holder: grid, cells: &diagonal}, 40, 20, pixelLook, 1), "\n")
	if !strings.Contains(pixels, "1 ▀▄    ") || !strings.Contains(pixels, "3   ▀▄  ") {
		t.Errorf("as pixels, the 6 by 4 grid should take 6 columns and 2 lines:\n%s", pixels)
	}
}

func TestAThreeDimensionalSpaceIsDrawnALayerAtATime(t *testing.T) {
	bowl := testSpace(t, "bowl", 1, "", 3, 2, 4)
	// One point on layer 1, at (1,1), and one on layer 3, at (3,2): 1 and 2*6+6 = 18.
	cells, _ := value.NewCellSet(bowl, []value.Int{value.NewIntFromGo(1), value.NewIntFromGo(18)})
	first := strings.Join(picture(drawing{title: "bowl_cells", marks: "in bowl_cells", holder: bowl, cells: &cells}, 40, 20, dotLook, 1), "\n")
	if !strings.Contains(first, "1 ● · · ") || !strings.Contains(first, "2 · · · ") || !strings.Contains(first, "layer 1 of 4 deep") {
		t.Errorf("layer 1 should show only its own point:\n%s", first)
	}
	third := strings.Join(picture(drawing{title: "bowl_cells", marks: "in bowl_cells", holder: bowl, cells: &cells}, 40, 20, dotLook, 3), "\n")
	if !strings.Contains(third, "1 · · · ") || !strings.Contains(third, "2 · · ● ") || !strings.Contains(third, "layer 3 of 4 deep") {
		t.Errorf("layer 3 should show only its own point:\n%s", third)
	}
	if beyond := strings.Join(picture(drawing{title: "bowl_cells", marks: "in bowl_cells", holder: bowl, cells: &cells}, 40, 20, dotLook, 9), "\n"); !strings.Contains(beyond, "layer 4 of 4 deep") {
		t.Errorf("a layer past the last should show the last:\n%s", beyond)
	}
}

func TestASpaceTooBigToDrawSaysHowMuchIsShown(t *testing.T) {
	wide := testSpace(t, "wide", 1, "", 200, 100)
	text := strings.Join(picture(drawing{title: "wide", marks: "in wide", holder: wide, cells: nil}, 50, 20, pixelLook, 1), "\n")
	if !strings.Contains(text, "46 by 30 of it fit here") {
		t.Errorf("a space wider and taller than the room should say how much of it is drawn:\n%s", text)
	}
}

func TestPictureOfASpaceSaysWhatItHolds(t *testing.T) {
	page := testSpace(t, "page", 0, "ab", 4, 2)
	if text := strings.Join(picture(drawing{title: "page", marks: "in page", holder: page, cells: nil}, 40, 20, pixelLook, 1), "\n"); !strings.Contains(text,
		"[4, 2] points, 2 cells each, from its palette, density 0 to 1 per point") {
		t.Errorf("a space's picture should say what it is:\n%s", text)
	}
}

func TestLayerKeysMoveThroughAThreeDimensionalSpace(t *testing.T) {
	editor := openEditor(t, "let bowl: Space = Space(shape: [3, 2, 4], capacity: 1, density: 0 to 1)\nlet bottom: CellSet[bowl] = bowl.at(1, 1, 1)\n")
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
	if !strings.Contains(editor.message, "space with three dimensions") {
		t.Errorf("[ and ] on something without layers should explain, got %q", editor.message)
	}
}

func TestWritingAWordOnAPageInAMT(t *testing.T) {
	editor := openEditor(t, `const letters: Palette = Palette("abcdefghijklmnopqrstuvwxyz ")
let page: Space = Space(shape: [8, 2], palette: letters, density: 0 to 1)
let hi: CellSet[page] = page.at(1, 1) & page.of("h") + page.at(2, 1) & page.of("i")
`)
	editor.Update(windowSize(110, 34))
	press(editor, ":debug", "<enter>", "nn")
	expectInView(t, editor, "line 3: hi = page{8, 36}", "1 hi······", "2 ········")
}
