package check

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
)

const fruitVolume = "let fruit: Volume = Volume(size: 64, density: 2% to 10%)\n"

func TestVolumes(t *testing.T) {
	expectValues(t, `
const cells_per_word: Int = 4
const fruit_count: Int = 200
let fruit: Volume = Volume(size: 64, density: 2% to 10%)
let fruit_names: Volume = Volume(size: fruit_count * cells_per_word, density: Ratio(1, 200) to Ratio(3, 200))
let steady: Volume = Volume(size: 32, density: 5%)
let fruit_size: Int = fruit.size
`, map[string]string{
		"fruit":       "Volume = Volume(size: 64, density: 2% to 10%)",
		"fruit_names": "Volume = Volume(size: 800, density: 1/200 to 3/200)",
		"steady":      "Volume = Volume(size: 32, density: 5%)",
		"fruit_size":  "Int = 64",
	})
}

func TestCellSetsAndTheirOperators(t *testing.T) {
	// The cells stand in for words, as chapter 5.5's example does with an
	// encoder: 1 apple, 2 red, 3 sweet, 4 cherry, 5 sour, 6 lemon, 7 yellow.
	expectValues(t, fruitVolume+`
let apple: CellSet[fruit] = fruit{1, 2, 3}
let cherry: CellSet[fruit] = fruit{4, 2, 5}
let lemon: CellSet[fruit] = fruit{6, 7, 5}
let red: CellSet[fruit] = fruit{2}
let nothing: CellSet[fruit] = fruit{}

let apple_or_lemon: CellSet[fruit] = apple + lemon
let apple_and_cherry: CellSet[fruit] = apple & cherry
let only_apple: CellSet[fruit] = apple - cherry
let where_they_differ: CellSet[fruit] = apple ^ cherry
let nothing_shared: CellSet[fruit] = apple & lemon

let apple_is_red: Bool = red in apple
let lemon_is_red: Bool = red in lemon
let same_cells: Bool = apple_and_cherry == red
let empty_is_everywhere: Bool = nothing in lemon
let apple_size: Int = apple.size
let repeated: CellSet[fruit] = fruit{3, 3, 1}
let precedence: CellSet[fruit] = apple + cherry & lemon
`, map[string]string{
		"apple":               "CellSet[fruit] = fruit{1, 2, 3}",
		"cherry":              "CellSet[fruit] = fruit{2, 4, 5}",
		"nothing":             "CellSet[fruit] = fruit{}",
		"apple_or_lemon":      "CellSet[fruit] = fruit{1, 2, 3, 5, 6, 7}",
		"apple_and_cherry":    "CellSet[fruit] = fruit{2}",
		"only_apple":          "CellSet[fruit] = fruit{1, 3}",
		"where_they_differ":   "CellSet[fruit] = fruit{1, 3, 4, 5}",
		"nothing_shared":      "CellSet[fruit] = fruit{}",
		"apple_is_red":        "Bool = true",
		"lemon_is_red":        "Bool = false",
		"same_cells":          "Bool = true",
		"empty_is_everywhere": "Bool = true",
		"apple_size":          "Int = 3",
		"repeated":            "CellSet[fruit] = fruit{1, 3}",
		"precedence":          "CellSet[fruit] = fruit{1, 2, 3, 5}", // & first, as * before +
	})
}

func TestCellSetsBeyondOneWord(t *testing.T) {
	// A cell set is held 64 cells to a word: these cross the boundaries.
	expectValues(t, "let wide: Volume = Volume(size: 200, density: 1% to 50%)\n"+`
let edges: CellSet[wide] = wide{1, 64, 65, 128, 129, 200}
let middle: CellSet[wide] = wide{64, 65, 66}
let shared: CellSet[wide] = edges & middle
let edge_count: Int = edges.size
`, map[string]string{
		"edges":      "CellSet[wide] = wide{1, 64, 65, 128, 129, 200}",
		"shared":     "CellSet[wide] = wide{64, 65}",
		"edge_count": "Int = 6",
	})
}

func TestIndexesAreCheckedBeforeRunning(t *testing.T) {
	expectProblem(t, fruitVolume+"let far: CellSet[fruit] = fruit{70}", source.Checking, 2, 33, "index 70 is outside fruit (1..64)")
	expectProblem(t, fruitVolume+"let none: CellSet[fruit] = fruit{0}", source.Checking, 2, 34, "index 0 is outside fruit (1..64)")
	expectProblem(t, fruitVolume+"const last: Int = 65\nlet far: CellSet[fruit] = fruit{3, last}", source.Checking, 3, 36,
		"index 65 is outside fruit (1..64)")
}

func TestIndexesKnownOnlyWhenRunningAreCheckedThen(t *testing.T) {
	program, problems := Source(fruitVolume + "let position: Int = 60 + 10\nlet far: CellSet[fruit] = fruit{3, position}")
	if len(problems) > 0 {
		t.Fatalf("position is a let, so the index can't be checked before running; got %v", problems)
	}
	_, problem := program.Run()
	if problem == nil || problem.Start.Line != 3 || problem.Start.Col != 36 ||
		!strings.Contains(problem.Message, "index 70 is outside fruit (1..64)") {
		t.Errorf("expected the index to be caught while running, at line 3 col 36, got %v", problem)
	}
}

func TestVolumesMadeFromConstantsAreCheckedBeforeRunning(t *testing.T) {
	expectProblem(t, "let fruit: Volume = Volume(size: 0, density: 2%)", source.Checking, 1, 21, "at least 1 cell")
	expectProblem(t, "let fruit: Volume = Volume(size: 64, density: 0% to 10%)", source.Checking, 1, 21, "more than 0%")
	expectProblem(t, "let fruit: Volume = Volume(size: 64, density: 2% to 110%)", source.Checking, 1, 21, "at most 100%")
	expectProblem(t, "let fruit: Volume = Volume(size: 64, density: 10% to 2%)", source.Checking, 1, 21, "10% is more than 2%")
	expectProblem(t, "let fruit: Volume = Volume(size: 64, density: 1%)", source.Checking, 1, 21,
		"at 1% of 64 cells, not even one cell could ever be active")
	expectProblem(t, "let fruit: Volume = Volume(size: 99999999, density: 1%)", source.Checking, 1, 21, "at most 16777216 cells")
}

func TestVolumesMadeWhenRunningAreCheckedThen(t *testing.T) {
	program, problems := Source("let size: Int = 0 * 64\nlet fruit: Volume = Volume(size: size, density: 2%)")
	if len(problems) > 0 {
		t.Fatalf("size is a let, so the volume can't be checked before running; got %v", problems)
	}
	_, problem := program.Run()
	if problem == nil || problem.Start.Line != 2 || !strings.Contains(problem.Message, "at least 1 cell") {
		t.Errorf("expected the volume to be refused while running, on line 2, got %v", problem)
	}
}

func TestVolumeConstructorProblems(t *testing.T) {
	expectProblem(t, "let fruit: Volume = Volume(64, 2%)", source.Checking, 1, 21, "Volume's values are labelled")
	expectProblem(t, "let fruit: Volume = Volume(density: 2%, size: 64)", source.Checking, 1, 21, "Volume's values are labelled")
	expectProblem(t, "let fruit: Volume = Volume(size: 64)", source.Checking, 1, 21, "Volume takes 2 values, labelled")
	expectProblem(t, "let fruit: Volume = Volume(size: 2%, density: 2%)", source.Checking, 1, 34, "a volume's size is how many cells it has, an Int")
	expectProblem(t, "let fruit: Volume = Volume(size: 64, density: 2 to 10%)", source.Checking, 1, 47, "a volume's density is the share of its cells that may be active, a Ratio")
	expectProblem(t, "let spread: Bool = 2% to 10% == 2%", source.Checking, 1, 20, "can only be a volume's density")
}

func TestVolumesHaveOneName(t *testing.T) {
	expectProblem(t, fruitVolume+"let same_fruit: Volume = fruit", source.Checking, 2, 26, "a volume or space has only one")
	expectProblem(t, "const fruit: Volume = Volume(size: 64, density: 2%)", source.Checking, 1, 1, "can't be a const")
	expectProblem(t, fruitVolume+"let both: Bool = fruit == fruit", source.Checking, 2, 18, "can't compare volumes or spaces with ==")
}

func TestCellSetsOfDifferentVolumesNeverMix(t *testing.T) {
	const two = fruitVolume + "let other: Volume = Volume(size: 32, density: 5%)\nlet apple: CellSet[fruit] = fruit{1, 2}\n"
	expectProblem(t, two+"let mixed: CellSet[fruit] = apple & other{3}", source.Checking, 4, 29,
		"can't intersect a CellSet of fruit with a CellSet of other: cell sets of different volumes never mix")
	expectProblem(t, two+"let mixed: CellSet[fruit] = apple - other{3}", source.Checking, 4, 29,
		"can't take a CellSet of other from a CellSet of fruit")
	expectProblem(t, two+"let mixed: Bool = other{3} in apple", source.Checking, 4, 19, "can't look for a CellSet of other in a CellSet of fruit")
	expectProblem(t, two+"let wrong: CellSet[other] = apple", source.Checking, 4, 29,
		"declared as CellSet[other], but its value is a CellSet of fruit")
	expectProblem(t, two+"let wrong: Bool = apple + 1 == apple", source.Checking, 4, 19, "can't join a CellSet of fruit with an Int")
	expectProblem(t, two+"let wrong: Int = 3 & 4", source.Checking, 4, 18, "& works on cell sets")
	expectProblem(t, two+"let wrong: Bool = apple < apple", source.Checking, 4, 19, "< doesn't work on cell sets")
}

func TestCellSetTypeProblems(t *testing.T) {
	expectProblem(t, fruitVolume+"let apple: CellSet = fruit{1}", source.Checking, 2, 12, "written in brackets: CellSet[fruit]")
	expectProblem(t, fruitVolume+"let apple: CellSet[plum] = fruit{1}", source.Checking, 2, 20, "no volume or space called plum")
	expectProblem(t, fruitVolume+"let apple_count: Int = 3\nlet apple: CellSet[apple_count] = fruit{1}", source.Checking, 3, 20,
		"apple_count is an Int, not a volume or space: a CellSet belongs to one")
	expectProblem(t, "let apple_count: Int = 3\nlet apple: Int = apple_count{1}", source.Checking, 2, 18,
		"apple_count is an Int, not a volume or space: { } picks cells from one")
	expectProblem(t, "let apple: CellSet[fruit] = 1\n"+fruitVolume, source.Checking, 1, 20, "used before it is declared, on line 2")
	expectProblem(t, fruitVolume+`let apple: CellSet[fruit] = fruit{"apple"}`, source.Checking, 2, 35, "a label in quotes belongs to an encoder: ask the encoder for it, as in fruit{words{\"apple\"}}")
	expectProblem(t, fruitVolume+`let apple: CellSet[fruit] = fruit{2%}`, source.Checking, 2, 35, "an Int, or by an encoding, but this is a Ratio")
	expectProblem(t, fruitVolume+"let busy: CellSet[fruit] = fruit.activity", source.Checking, 2, 34, "they don't run yet")
	expectProblem(t, fruitVolume+"let colour: Int = fruit{1}.colour", source.Checking, 2, 28, "a CellSet has no field called colour")
	expectProblem(t, fruitVolume+"let digits: Int = fruit.size.size", source.Checking, 2, 30, "Int values have no fields")
}

func TestFunctionsOverVolumes(t *testing.T) {
	expectValues(t, `
const cells_per_word: Int = 4

fn sized_volume(word_count: Int, words_active: Int, headroom: Int) -> Volume {
   let size: Int = word_count * cells_per_word
   let most_active: Int = words_active * cells_per_word
   let resting_density: Ratio = Ratio(most_active, size)
   let highest_density: Ratio = resting_density * Ratio(headroom, 1)
   return Volume(size: size, density: resting_density to highest_density)
}

fn first_cells(fruit: Volume, count: Int) -> CellSet[fruit] {
   let first: CellSet[fruit] = fruit{1, 2}
   let more: CellSet[fruit] = fruit{count}
   return first + more
}

fn shared_cells(fruit: Volume, first: CellSet[fruit], second: CellSet[fruit]) -> CellSet[fruit] {
   return first & second
}

fn scratch_count(size: Int) -> Int {
   let scratch: Volume = Volume(size: size, density: 50%)
   let picked: CellSet[scratch] = scratch{1, 2, 3}
   return picked.size
}

let fruit_names: Volume = sized_volume(word_count: 200, words_active: 1, headroom: 3)
let apples: Volume = Volume(size: 64, density: 2% to 10%)
let early_apples: CellSet[apples] = first_cells(apples, 10)
let late_apples: CellSet[apples] = apples{2, 10, 40}
let both: CellSet[apples] = shared_cells(apples, early_apples, late_apples)
let early_names: CellSet[fruit_names] = first_cells(fruit_names, 5)
let counted: Int = scratch_count(16)
`, map[string]string{
		"fruit_names":  "Volume = Volume(size: 800, density: 1/200 to 3/200)",
		"early_apples": "CellSet[apples] = apples{1, 2, 10}",
		"both":         "CellSet[apples] = apples{2, 10}",
		"early_names":  "CellSet[fruit_names] = fruit_names{1, 2, 5}",
		"counted":      "Int = 3",
	})
}

func TestFunctionsOverVolumesKeepVolumesApart(t *testing.T) {
	const shared = "fn shared_cells(fruit: Volume, first: CellSet[fruit], second: CellSet[fruit]) -> CellSet[fruit] {\n" +
		"   return first & second\n}\n"
	const two = fruitVolume + "let other: Volume = Volume(size: 32, density: 5%)\n"
	expectProblem(t, shared+two+"let mixed: CellSet[fruit] = shared_cells(fruit, fruit{1}, other{1})", source.Checking, 6, 59,
		"shared_cells's parameter second is a CellSet of fruit, but this is a CellSet of other")
	expectProblem(t, shared+two+"let wrong: CellSet[other] = shared_cells(fruit, fruit{1}, fruit{2})", source.Checking, 6, 29,
		"declared as CellSet[other], but its value is a CellSet of fruit")
	expectProblem(t, shared+fruitVolume+"let wrong: CellSet[fruit] = shared_cells(Volume(size: 8, density: 50%), fruit{1}, fruit{2})",
		source.Checking, 5, 42, "pass a volume to shared_cells by its name")
}

func TestFunctionsSeeOnlyTheVolumesTheyAreGiven(t *testing.T) {
	expectProblem(t, fruitVolume+"fn first_cell(apples: Volume) -> CellSet[fruit] {\n   return apples{1}\n}", source.Checking, 2, 42,
		"first_cell can only use the volumes and spaces it is given, but fruit is at the top of the file")
	expectProblem(t, fruitVolume+"fn count_cells() -> Int {\n   return fruit.size\n}", source.Checking, 3, 11,
		"pass it in as a parameter")
	expectProblem(t, "fn make(size: Int) -> CellSet[scratch] {\n   let scratch: Volume = Volume(size: size, density: 50%)\n   return scratch{1}\n}",
		source.Checking, 1, 31, "there is no volume or space called scratch here")
	expectProblem(t, "fn passed(fruit: Volume) -> Volume {\n   return fruit\n}", source.Checking, 2, 11,
		"returns a new volume, but fruit was given to it")
	expectProblem(t, "fn count(apple_count: mut Int) -> Int {\n   return apple_count\n}", source.Checking, 1, 23,
		"mut marks a volume or space that a function changes")
}

func TestMutIsAllowedOnVolumes(t *testing.T) {
	// Nothing writes to a volume yet, but marking one is already meaningful.
	expectValues(t, "fn count_cells(fruit: mut Volume) -> Int {\n   return fruit.size\n}\n"+fruitVolume+
		"let fruit_size: Int = count_cells(fruit)", map[string]string{"fruit_size": "Int = 64"})
}
