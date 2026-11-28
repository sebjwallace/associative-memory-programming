package amt

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

func testVolume(t *testing.T, name string, size int) *value.Volume {
	t.Helper()
	lowest, _ := value.NewPercent("50")
	volume, problem := value.NewVolume(value.NewIntFromGo(size), lowest, lowest)
	if problem != nil {
		t.Fatal(problem)
	}
	volume.Name = name
	return volume
}

func testCells(t *testing.T, volume *value.Volume, indexes ...int) *value.CellSet {
	t.Helper()
	var ints []value.Int
	for _, index := range indexes {
		ints = append(ints, value.NewIntFromGo(index))
	}
	cells, problem := value.NewCellSet(volume, ints)
	if problem != nil {
		t.Fatal(problem)
	}
	return &cells
}

func TestWrappedLinesPreferRoundSquareRows(t *testing.T) {
	cases := []struct {
		size, width, lines int
		look               look
		columns            int
	}{
		{64, 60, 20, dotLook, 8},     // 8 by 8, a mark and a space a cell
		{100, 60, 20, dotLook, 10},   // 10 by 10
		{3, 60, 20, dotLook, 3},      // fewer cells than any round row
		{64, 60, 20, pixelLook, 8},   // 8 by 8 pixels, in 4 lines
		{800, 50, 13, pixelLook, 32}, // 32 by 25 pixels, in 13 lines
		{800, 50, 13, dotLook, 20},   // as dots it can't fit: as wide as fits, after the row numbers
	}
	for _, testCase := range cases {
		layout := lineLayout(testCase.size, testCase.width, testCase.lines, testCase.look, "a line of cells with no shape")
		if layout.columns != testCase.columns {
			t.Errorf("%d cells in %d by %d as %v: %d to a row, expected %d", testCase.size, testCase.width,
				testCase.lines, testCase.look, layout.columns, testCase.columns)
		}
	}
}

func TestDotsMarkTheCellsOfASet(t *testing.T) {
	fruit := testVolume(t, "fruit", 16)
	text := strings.Join(picture(drawing{title: "apple", marks: "in apple", holder: fruit, cells: testCells(t, fruit, 1, 2, 16)}, 40, 20, dotLook, 1), "\n")
	for _, expected := range []string{"apple", "3 of 16 cells of fruit", "● in apple  · a cell", " 1 ● ● · · ", " 5 · · · · ",
		"13 · · · ● ", "a line of cells with no shape, 4 to a row", "z to shrink"} {
		if !strings.Contains(text, expected) {
			t.Errorf("the picture should contain %q:\n%s", expected, text)
		}
	}
}

func TestPictureOfAVolumeSaysWhatItCanHold(t *testing.T) {
	fruit := testVolume(t, "fruit", 16)
	text := strings.Join(picture(drawing{title: "fruit", marks: "in fruit", holder: fruit, cells: nil}, 40, 20, dotLook, 1), "\n")
	if !strings.Contains(text, "16 cells, density 50%: at most 8 active at once") || strings.Contains(text, "●") {
		t.Errorf("a volume's picture should describe it and mark nothing:\n%s", text)
	}
}

func TestPixelsShowMembershipWithoutColour(t *testing.T) {
	// Tests run without colour, so each character's shape must carry the meaning.
	names := testVolume(t, "names", 800)
	text := strings.Join(picture(drawing{title: "some", marks: "in some", holder: names, cells: testCells(t, names, 1, 33, 34, 66)}, 50, 18, pixelLook, 1), "\n")
	// 32 to a row: the first line holds cells 1–32 above 33–64, so cell 1 sits
	// above 33 (both in), and 34 below 2 (lower only). The second line holds
	// 65–96 above 97–128, so 66 is the upper half of its second column.
	if !strings.Contains(text, "  1 █▄") || !strings.Contains(text, " 65  ▀") {
		t.Errorf("the pixels should mark upper and lower cells by shape:\n%s", text)
	}
	for _, expected := range []string{"in some: ▀ upper, ▄ lower, █ both", "a line of cells with no shape, 32 to a row", "z to enlarge"} {
		if !strings.Contains(text, expected) {
			t.Errorf("the picture should say %q:\n%s", expected, text)
		}
	}
}

func TestPicturesSayWhenNotAllCellsFit(t *testing.T) {
	huge := testVolume(t, "huge", 100000)
	text := strings.Join(picture(drawing{title: "huge", marks: "in huge", holder: huge, cells: nil}, 40, 10, pixelLook, 1), "\n")
	if !strings.Contains(text, "fit here") || !strings.Contains(text, "1–") {
		t.Errorf("a volume too big to draw should say how much is shown:\n%s", text)
	}
}

func TestOutputModeDrawsTheSelectedCellSet(t *testing.T) {
	editor := openEditor(t, "let fruit: Volume = Volume(size: 16, density: 25%)\nlet apple: CellSet[fruit] = fruit{1, 2}\nlet count: Int = apple.size\n")
	editor.Update(windowSize(100, 30))
	press(editor, ":run", "<enter>")
	if strings.Contains(editor.View(), "2 of 16 cells") {
		t.Errorf("pictures are drawn only in output mode")
	}
	press(editor, "<tab>", "j")
	view := editor.View()
	if !strings.Contains(view, "2 of 16 cells of fruit") || !strings.Contains(view, "│ ") || !strings.Contains(view, "z to enlarge") {
		t.Errorf("selecting a cell set should draw it beside the list, in pixels:\n%s", view)
	}
	press(editor, "z")
	if !strings.Contains(editor.View(), "● in apple") {
		t.Errorf("z should switch to dots:\n%s", editor.View())
	}
	press(editor, "k")
	if !strings.Contains(editor.View(), "16 cells, density 25%: at most 4 active at once") {
		t.Errorf("selecting a volume should draw it:\n%s", editor.View())
	}
	press(editor, "jj")
	if strings.Contains(editor.View(), "│ ") {
		t.Errorf("an Int has no picture:\n%s", editor.View())
	}
}
