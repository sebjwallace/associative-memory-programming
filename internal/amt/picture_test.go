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

func TestLayoutPrefersRoundSquareGrids(t *testing.T) {
	cases := []struct {
		size, width, rows int
		columns           int
		stacked           bool
	}{
		{64, 60, 20, 8, false},    // 8 by 8, a mark and a space a cell
		{100, 60, 20, 10, false},  // 10 by 10
		{3, 60, 20, 3, false},     // fewer cells than any round row
		{800, 50, 13, 32, true},   // too tall at two characters a cell: two rows to a line
		{800, 200, 30, 32, false}, // with room, 32 a row is closest to square
	}
	for _, testCase := range cases {
		columns, stacked, fits := layout(testCase.size, testCase.width, testCase.rows)
		if columns != testCase.columns || stacked != testCase.stacked || !fits {
			t.Errorf("layout(%d cells in %d by %d) = %d columns, stacked %v, fits %v; expected %d columns, stacked %v",
				testCase.size, testCase.width, testCase.rows, columns, stacked, fits, testCase.columns, testCase.stacked)
		}
	}
	if _, _, fits := layout(1<<20, 50, 10); fits {
		t.Errorf("a million cells can't fit in 50 by 10")
	}
}

func TestPictureMarksTheCellsOfASet(t *testing.T) {
	fruit := testVolume(t, "fruit", 16)
	lines := picture("apple", fruit, testCells(t, fruit, 1, 2, 16), 40, 20)
	text := strings.Join(lines, "\n")
	for _, expected := range []string{"apple", "3 of 16 cells of fruit", "● in apple  · a cell", " 1 ● ● · · ", " 5 · · · · ", "13 · · · ● "} {
		if !strings.Contains(text, expected) {
			t.Errorf("the picture should contain %q:\n%s", expected, text)
		}
	}
}

func TestPictureOfAVolumeSaysWhatItCanHold(t *testing.T) {
	fruit := testVolume(t, "fruit", 16)
	text := strings.Join(picture("fruit", fruit, nil, 40, 20), "\n")
	if !strings.Contains(text, "16 cells, density 50%: at most 8 active at once") || strings.Contains(text, "●") {
		t.Errorf("a volume's picture should describe it and mark nothing:\n%s", text)
	}
}

func TestStackedPictureShowsMembershipWithoutColour(t *testing.T) {
	// Tests run without colour, so each character's shape must carry the meaning.
	names := testVolume(t, "names", 800)
	lines := picture("some", names, testCells(t, names, 1, 33, 34, 66), 50, 16)
	text := strings.Join(lines, "\n")
	// With 32 a row, the first line holds cells 1–32 above 33–64: cell 1 sits
	// above 33 (both in), and 34 below 2 (lower only). The second line holds
	// 65–96 above 97–128, so 66 is the upper half of its second column.
	if !strings.Contains(text, "  1 █▄") || !strings.Contains(text, " 65  ▀") {
		t.Errorf("the stacked picture should mark upper and lower cells by shape:\n%s", text)
	}
	if !strings.Contains(text, "▀ upper cell in some, ▄ lower, █ both: two rows to a line, 32 cells a row") {
		t.Errorf("the stacked picture should explain how to read it:\n%s", text)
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
	if !strings.Contains(view, "2 of 16 cells of fruit") || !strings.Contains(view, "│ ") {
		t.Errorf("selecting a cell set should draw it beside the list:\n%s", view)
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
