package check

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
)

const gridSpace = "let grid: Space = Space(shape: [12, 8], capacity: 1, density: 0 to 1)\n"
const pageSpace = "const letters: Palette = Palette(\"abcdefghijklmnopqrstuvwxyz \")\n" +
	"let page: Space = Space(shape: [10, 3], palette: letters, density: 0 to 1)\n"

func TestSpaces(t *testing.T) {
	expectValues(t, pageSpace+`
const across: Int = 12
let grid: Space = Space(shape: [across, 8], capacity: 1, density: 0 to 1)
let automaton: Space = Space(shape: [16, 16], capacity: 2, density: 1)
let bowl: Space = Space(shape: [6, 6, 3], capacity: 1, density: 0 to 1)
let grid_size: Int = grid.size
let page_size: Int = page.size
let page_capacity: Int = page.capacity
let letter_count: Int = letters.size
`, map[string]string{
		"letters":       `Palette = Palette("abcdefghijklmnopqrstuvwxyz ")`,
		"page":          `Space = Space(shape: [10, 3], palette: Palette("abcdefghijklmnopqrstuvwxyz "), density: 0 to 1)`,
		"grid":          "Space = Space(shape: [12, 8], capacity: 1, density: 0 to 1)",
		"automaton":     "Space = Space(shape: [16, 16], capacity: 2, density: 1)",
		"bowl":          "Space = Space(shape: [6, 6, 3], capacity: 1, density: 0 to 1)",
		"grid_size":     "Int = 96",
		"page_size":     "Int = 810", // 30 points of 27 cells
		"page_capacity": "Int = 27",
		"letter_count":  "Int = 27",
	})
}

func TestPointsAndValues(t *testing.T) {
	// A space's cells run point by point: page's point (2, 1) holds cells
	// 28 to 54, and its "h" (the 8th entry) is cell 35.
	expectValues(t, pageSpace+gridSpace+`
let first_point: CellSet[page] = page.at(1, 1)
let h_at_two: CellSet[page] = page.at(2, 1) & page.of("h")
let hi: CellSet[page] = page.at(1, 1) & page.of("h") + page.at(2, 1) & page.of("i")
let every_h: Int = page.of("h").size
let by_position: Bool = page.of(8) == page.of("h")
let corner: CellSet[grid] = grid.at(1, 1)
let second_row: CellSet[grid] = grid.at(1, 2)
let lit: CellSet[grid] = grid.of(1)
`, map[string]string{
		"h_at_two":    "CellSet[page] = page{35}",
		"hi":          "CellSet[page] = page{8, 36}",
		"every_h":     "Int = 30",
		"by_position": "Bool = true",
		"corner":      "CellSet[grid] = grid{1}",
		"second_row":  "CellSet[grid] = grid{13}",
	})
	values := run(t, pageSpace+"let first_point: CellSet[page] = page.at(1, 1)\n")
	if !strings.HasPrefix(values["first_point"], "CellSet[page] = page{1, 2, 3, ") || !strings.HasSuffix(values["first_point"], "26, 27}") {
		t.Errorf("a point's cells are all of its capacity: got %s", values["first_point"])
	}
}

func TestSpacesAreCheckedBeforeRunning(t *testing.T) {
	expectProblem(t, "let grid: Space = Space(shape: [12, 0], capacity: 1, density: 0 to 1)", source.Checking, 1, 19,
		"at least 1 point along each dimension, but it has 0 down")
	expectProblem(t, "let grid: Space = Space(shape: [12, 8], capacity: 0, density: 0 to 1)", source.Checking, 1, 19, "capacity")
	expectProblem(t, "let grid: Space = Space(shape: [12, 8], capacity: 2, density: 0 to 3)", source.Checking, 1, 19,
		"each point holds 2 cells, so no more than 2 can be active at once")
	expectProblem(t, "let grid: Space = Space(shape: [12, 8], capacity: 2, density: 0)", source.Checking, 1, 19, "no cell could ever be active")
	expectProblem(t, "let grid: Space = Space(shape: [12, 8], capacity: 2, density: 2 to 1)", source.Checking, 1, 19, "2 is more than 1")
	expectProblem(t, "let grid: Space = Space(shape: [5000, 5000], capacity: 1, density: 1)", source.Checking, 1, 19, "at most 16777216 cells")
	expectProblem(t, gridSpace+"let far: CellSet[grid] = grid.at(13, 1)", source.Checking, 2, 34, "coordinate 13 is outside grid, which runs 1..12 across")
	expectProblem(t, gridSpace+"let far: CellSet[grid] = grid.at(1, 2, 3)", source.Checking, 2, 26, "grid has 2 dimensions")
	expectProblem(t, gridSpace+"let far: CellSet[grid] = grid{97}", source.Checking, 2, 31, "index 97 is outside grid (1..96)")
	expectProblem(t, pageSpace+`let far: CellSet[page] = page.of("?")`, source.Checking, 3, 34, `"?" is not in the palette`)
	expectProblem(t, pageSpace+"let far: CellSet[page] = page.of(28)", source.Checking, 3, 34, "a value's position is 1..27, but this is 28")
	expectProblem(t, gridSpace+`let far: CellSet[grid] = grid.of("a")`, source.Checking, 2, 34, "grid has no palette")
}

func TestPositionsKnownOnlyWhenRunningAreCheckedThen(t *testing.T) {
	program, problems := Source(gridSpace + "let across: Int = 6 * 3\nlet far: CellSet[grid] = grid.at(across, 1)")
	if len(problems) > 0 {
		t.Fatalf("across is a let, so it can't be checked before running; got %v", problems)
	}
	_, problem := program.Run()
	if problem == nil || problem.Start.Line != 3 || !strings.Contains(problem.Message, "coordinate 18 is outside grid, which runs 1..12 across") {
		t.Errorf("expected the coordinate to be caught while running, on line 3, got %v", problem)
	}
}

func TestPaletteProblems(t *testing.T) {
	expectProblem(t, `const letters: Palette = Palette("abca")`, source.Checking, 1, 26, `"a" is in the palette twice`)
	expectProblem(t, `const letters: Palette = Palette("")`, source.Checking, 1, 26, "at least one entry")
	expectProblem(t, `const letters: Palette = Palette(3)`, source.Checking, 1, 34, "made from text")
	expectProblem(t, `const letters: Palette = Palette(entries: "ab")`, source.Checking, 1, 26, "one text, unlabelled")
	expectProblem(t, `let grid: Space = Space(shape: [4, 4], palette: 3, density: 1)`, source.Checking, 1, 49, "a Palette, but this is an Int")
}

func TestSpaceConstructorProblems(t *testing.T) {
	expectProblem(t, "let grid: Space = Space(shape: [4, 4], density: 1)", source.Checking, 1, 19, "Space takes 3 values")
	expectProblem(t, "let grid: Space = Space(shape: 4, capacity: 1, density: 1)", source.Checking, 1, 32, "in brackets, as in shape: [16, 8]")
	expectProblem(t, "let grid: Space = Space(shape: [4, 4], capacity: 1, density: 1%)", source.Checking, 1, 62, "counts the cells that may be active at each point")
	expectProblem(t, "let grid: Space = Space(size: 16, capacity: 1, density: 1)", source.Checking, 1, 19, "Space's values are labelled")
	expectProblem(t, "let fruit: Volume = Volume(shape: [4, 4], density: 50%)", source.Checking, 1, 21, "a volume has no shape")
	expectProblem(t, fruitVolume+"let first: CellSet[fruit] = fruit.at(1)", source.Checking, 2, 35, "a volume has no shape: pick a volume's cells by index")
	expectProblem(t, "const grid: Space = Space(shape: [4, 4], capacity: 1, density: 1)", source.Checking, 1, 1, "can't be a const")
	expectProblem(t, gridSpace+"let same_grid: Space = grid", source.Checking, 2, 24, "has only one")
	expectProblem(t, gridSpace+"let corner: CellSet[grid] = grid.near(1, 1)", source.Checking, 2, 34, "a Space has no method called near")
	expectProblem(t, gridSpace+"let corner: CellSet[grid] = grid.at(x: 1, 1)", source.Checking, 2, 37, ".at's values have no labels")
	expectProblem(t, gridSpace+"let both: Bool = grid == grid", source.Checking, 2, 18, "can't compare volumes or spaces")
}

func TestCellSetsOfVolumesAndSpacesNeverMix(t *testing.T) {
	expectProblem(t, fruitVolume+gridSpace+"let mixed: CellSet[fruit] = fruit{1} + grid{1}", source.Checking, 3, 29,
		"can't join a CellSet of fruit with a CellSet of grid: cell sets of different volumes never mix")
	expectProblem(t, gridSpace+"let other: Space = Space(shape: [12, 8], capacity: 1, density: 1)\nlet mixed: Bool = grid{1} == other{1}",
		source.Checking, 3, 19, "can't compare a CellSet of grid with a CellSet of other")
}

func TestFunctionsOverSpaces(t *testing.T) {
	expectValues(t, `
fn corner_of(space: Space) -> CellSet[space] {
   return space.at(1, 1)
}

fn page_of(across: Int, down: Int, entries: Palette) -> Space {
   return Space(shape: [across, down], palette: entries, density: 0 to 1)
}

const letters: Palette = Palette("ab")
let grid: Space = Space(shape: [4, 3], capacity: 1, density: 0 to 1)
let corner: CellSet[grid] = corner_of(grid)
let page: Space = page_of(5, 2, letters)
let page_corner: CellSet[page] = corner_of(page)
`, map[string]string{
		"corner":      "CellSet[grid] = grid{1}",
		"page":        `Space = Space(shape: [5, 2], palette: Palette("ab"), density: 0 to 1)`,
		"page_corner": "CellSet[page] = page{1, 2}",
	})
	expectProblem(t, "fn corner_of(space: Space) -> CellSet[space] {\n   return space.at(1, 1)\n}\n"+fruitVolume+
		"let corner: CellSet[fruit] = corner_of(fruit)", source.Checking, 5, 40, "corner_of's parameter space is a Space, but this is a Volume")
	expectProblem(t, "fn passed(space: Space) -> Space {\n   return space\n}", source.Checking, 2, 11,
		"returns a new space, but space was given to it")
}

func TestSpacesInsideFunctionsAreCheckedWhenTheyRun(t *testing.T) {
	program, problems := Source("fn corner_of(space: Space) -> CellSet[space] {\n   return space.at(1, 1)\n}\n" +
		"let line: Space = Space(shape: [10], capacity: 1, density: 1)\nlet corner: CellSet[line] = corner_of(line)")
	if len(problems) > 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	if _, problem := program.Run(); problem == nil || problem.Start.Line != 2 || !strings.Contains(problem.Message, "line has 1 dimensions") {
		t.Errorf("a space of the wrong dimensions given to .at should be refused while running, on line 2: %v", problem)
	}
}
