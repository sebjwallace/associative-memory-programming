package check

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
)

const tableVolume = "let table: Volume = Volume(shape: [12, 8], density: 2% to 10%)\n"

func TestShapedVolumes(t *testing.T) {
	expectValues(t, `
const across: Int = 12
let table: Volume = Volume(shape: [across, 8], density: 2% to 10%)
let bowl: Volume = Volume(shape: [8, 8, 4], density: 1% to 5%)
let line: Volume = Volume(shape: [10], density: 10%)
let table_size: Int = table.size
let bowl_size: Int = bowl.size
`, map[string]string{
		"table":      "Volume = Volume(shape: [12, 8], density: 2% to 10%)",
		"bowl":       "Volume = Volume(shape: [8, 8, 4], density: 1% to 5%)",
		"line":       "Volume = Volume(shape: [10], density: 10%)",
		"table_size": "Int = 96",
		"bowl_size":  "Int = 256",
	})
}

func TestCellsByCoordinates(t *testing.T) {
	// Indexes run across first: in [12, 8], (1, 2) is index 13.
	expectValues(t, tableVolume+"let bowl: Volume = Volume(shape: [8, 8, 4], density: 1% to 5%)\n"+`
let corner: CellSet[table] = table.at(1, 1)
let far_corner: CellSet[table] = table.at(12, 8)
let second_row: CellSet[table] = table.at(1, 2)
let same_place: Bool = table.at(3, 2) == table{15}
let row: CellSet[table] = table.at(1, 1) + table.at(2, 1) + table.at(3, 1)
let deep: CellSet[bowl] = bowl.at(2, 3, 4)
`, map[string]string{
		"corner":     "CellSet[table] = table{1}",
		"far_corner": "CellSet[table] = table{96}",
		"second_row": "CellSet[table] = table{13}",
		"same_place": "Bool = true",
		"row":        "CellSet[table] = table{1, 2, 3}",
		"deep":       "CellSet[bowl] = bowl{210}", // 2 + (3-1)*8 + (4-1)*64
	})
}

func TestCoordinatesAreCheckedBeforeRunning(t *testing.T) {
	expectProblem(t, tableVolume+"let far: CellSet[table] = table.at(13, 1)", source.Checking, 2, 36,
		"coordinate 13 is outside table, which runs 1..12 across")
	expectProblem(t, tableVolume+"let far: CellSet[table] = table.at(1, 9)", source.Checking, 2, 39,
		"coordinate 9 is outside table, which runs 1..8 down")
	expectProblem(t, tableVolume+"let far: CellSet[table] = table.at(0, 1)", source.Checking, 2, 36, "coordinate 0 is outside table")
	expectProblem(t, tableVolume+"let far: CellSet[table] = table.at(1, 2, 3)", source.Checking, 2, 27,
		"table has 2 dimensions, so .at takes 2 coordinates, but this gives 3")
	expectProblem(t, tableVolume+"let far: CellSet[table] = table{97}", source.Checking, 2, 33, "index 97 is outside table (1..96)")
	expectProblem(t, fruitVolume+"let first: CellSet[fruit] = fruit.at(1)", source.Checking, 2, 35, "fruit has no shape")
}

func TestCoordinatesKnownOnlyWhenRunningAreCheckedThen(t *testing.T) {
	program, problems := Source(tableVolume + "let across: Int = 6 * 3\nlet far: CellSet[table] = table.at(across, 1)")
	if len(problems) > 0 {
		t.Fatalf("across is a let, so it can't be checked before running; got %v", problems)
	}
	_, problem := program.Run()
	if problem == nil || problem.Start.Line != 3 || !strings.Contains(problem.Message, "coordinate 18 is outside table, which runs 1..12 across") {
		t.Errorf("expected the coordinate to be caught while running, on line 3, got %v", problem)
	}
}

func TestShapesInFunctions(t *testing.T) {
	expectValues(t, `
fn corner_of(space: Volume) -> CellSet[space] {
   return space.at(1, 1)
}

fn grid_of(across: Int, down: Int) -> Volume {
   return Volume(shape: [across, down], density: 50%)
}

let table: Volume = grid_of(4, 3)
let corner: CellSet[table] = corner_of(table)
`, map[string]string{
		"table":  "Volume = Volume(shape: [4, 3], density: 50%)",
		"corner": "CellSet[table] = table{1}",
	})

	// Inside a function the volume's shape isn't known, so it's checked when it runs.
	program, problems := Source("fn corner_of(space: Volume) -> CellSet[space] {\n   return space.at(1, 1)\n}\n" +
		fruitVolume + "let corner: CellSet[fruit] = corner_of(fruit)")
	if len(problems) > 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	if _, problem := program.Run(); problem == nil || problem.Start.Line != 2 || !strings.Contains(problem.Message, "fruit has no shape") {
		t.Errorf("a volume with no shape given to .at should be refused while running, on line 2: %v", problem)
	}
}

func TestShapeProblems(t *testing.T) {
	expectProblem(t, "let table: Volume = Volume(shape: 12, density: 2%)", source.Checking, 1, 35, "in brackets, as in shape: [12, 8]")
	expectProblem(t, "let table: Volume = Volume(shape: [], density: 2%)", source.Checking, 1, 35, "in brackets, as in shape: [12, 8]")
	expectProblem(t, "let table: Volume = Volume(shape: [12, 2%], density: 2%)", source.Checking, 1, 40, "in Ints, but this is a Ratio")
	expectProblem(t, "let table: Volume = Volume(shape: [12, 0], density: 2%)", source.Checking, 1, 21,
		"at least 1 place along each dimension, but it has 0 down")
	expectProblem(t, "let table: Volume = Volume(shape: [5000, 5000], density: 2%)", source.Checking, 1, 21, "at most 16777216 cells")
	expectProblem(t, "let table: Volume = Volume(shape: [4, 4], density: 1%)", source.Checking, 1, 21, "not even one cell could ever be active")
	expectProblem(t, "let places: Int = [12, 8]", source.Checking, 1, 19, "can only be a volume's shape")
	expectProblem(t, tableVolume+"let corner: CellSet[table] = table.near(1, 1)", source.Checking, 2, 36, "a Volume has no method called near")
	expectProblem(t, tableVolume+"let corner: Int = table.at(1, 1).at(1)", source.Checking, 2, 34, "a CellSet of table has no methods")
	expectProblem(t, tableVolume+"let corner: CellSet[table] = table.at(x: 1, 1)", source.Checking, 2, 39, "coordinates have no labels")
}
