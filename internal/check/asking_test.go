package check

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// The scene of chapter 8.3: apple and cherry share red. Neither is fixed, so
// that a cue they both claim equally is a true tie.
const orchard = `const words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour lemon yellow banana")
let fruit: Volume = Volume(size: 64, density: 2% to 10%)
let apple: Assembly[fruit] = write fruit using words <"apple", "red", "sweet">
let cherry: Assembly[fruit] = write fruit using words <"cherry", "red", "sour">
`

func TestCompletingACue(t *testing.T) {
	expectValues(t, orchard+`
let apple_completion: Result[fruit] = complete(fruit, fruit{words{"apple"}})
let completed_cells: CellSet[fruit] = apple_completion.cells
let apple_settled: Bool = apple_completion.settled
let apple_heat: Int = apple_completion.heat.total
`, map[string]string{
		"apple_completion": "Result[fruit] = completed to apple (1 given, 2 recalled); no ties; heat: none",
		"completed_cells":  "CellSet[fruit] = fruit{1, 2, 3}",
		"apple_settled":    "Bool = true",
		"apple_heat":       "Int = 0",
	})
}

func TestATrueTieIsHeldNotBroken(t *testing.T) {
	expectValues(t, orchard+`
let red_completion: Result[fruit] = complete(fruit, fruit{words{"red"}})
let red_settled: Bool = red_completion.settled
let tied_count: Int = red_completion.ties.size
let contested: CellSet[fruit] = red_completion.heat.contested
let nothing_completed: Int = red_completion.candidates.size
`, map[string]string{
		"red_completion":    "Result[fruit] = nothing completed; tied: apple | cherry (1 cell each); heat: contested at fruit{2}",
		"red_settled":       "Bool = false",
		"tied_count":        "Int = 2",
		"contested":         "CellSet[fruit] = fruit{2}",
		"nothing_completed": "Int = 0",
	})
}

func TestOneMoreCellOfSupportIsEnough(t *testing.T) {
	expectValues(t, orchard+`
let red_and_sweet: Result[fruit] = complete(fruit, fruit{words{"red"}, words{"sweet"}})
`, map[string]string{
		"red_and_sweet": "Result[fruit] = completed to apple (2 given, 1 recalled); no ties; heat: none",
	})
}

func TestWhatNothingExplainsIsHeat(t *testing.T) {
	expectValues(t, orchard+`
let banana_completion: Result[fruit] = complete(fruit, fruit{words{"banana"}})
let apple_and_banana: Result[fruit] = complete(fruit, fruit{words{"apple"}, words{"banana"}})
let banana_heat: Int = apple_and_banana.heat.at(fruit{words{"banana"}})
let apple_heat: Int = apple_and_banana.heat.at(fruit{words{"apple"}})
let unexplained: CellSet[fruit] = apple_and_banana.heat.unexplained
let share_of_fruit: Ratio = apple_and_banana.heat.proportion
`, map[string]string{
		"banana_completion": "Result[fruit] = nothing completed; no ties; heat: unexplained at fruit{8}",
		"apple_and_banana":  "Result[fruit] = completed to apple (1 given, 2 recalled); no ties; heat: unexplained at fruit{8}",
		"banana_heat":       "Int = 1",
		"apple_heat":        "Int = 0",
		"unexplained":       "CellSet[fruit] = fruit{8}",
		"share_of_fruit":    "Ratio = 1/64",
	})
}

func TestEachContestSettlesItsOwnCells(t *testing.T) {
	// apple and lemon claim different cells, so they aren't rivals: both complete.
	expectValues(t, orchard+`
let lemon: Assembly[fruit] = write fruit using words <"lemon", "yellow">
let both: Result[fruit] = complete(fruit, fruit{words{"apple"}, words{"lemon"}})
`, map[string]string{
		"both": "Result[fruit] = completed to apple (1 given, 2 recalled), lemon (1 given, 1 recalled); no ties; heat: none",
	})
}

func TestResultsAtMoreThanOneLevel(t *testing.T) {
	// red_things is what apple and cherry share: asked for "red", it settles,
	// while which of apple and cherry stays open (chapter 8.3).
	expectValues(t, orchard+`
let red_things: Assembly[fruit] = write fruit <apple.cells & cherry.cells>
let red_completion: Result[fruit] = complete(fruit, fruit{words{"red"}})
`, map[string]string{
		"red_completion": "Result[fruit] = settled red_things (1 given, 0 recalled); tied: apple | cherry (1 cell each); heat: contested at fruit{2}",
	})
}

func TestFixedStructureAlwaysWins(t *testing.T) {
	// A fixed assembly can never be outcompeted (chapter 7.4): even with less support.
	expectValues(t, orchard+`
let red_rule: Assembly[fruit] = write fruit using words <"red"> fixed
let red_completion: Result[fruit] = complete(fruit, fruit{words{"red"}, words{"sweet"}})
`, map[string]string{
		"red_completion": "Result[fruit] = completed to red_rule (1 given, 0 recalled), apple (2 given, 1 recalled); no ties; heat: none",
	})
}

func TestTheSameStructureWrittenTwiceIsOneAnswer(t *testing.T) {
	expectValues(t, orchard+`
let apple_again: Assembly[fruit] = write fruit using words <"apple", "red", "sweet">
let apple_completion: Result[fruit] = complete(fruit, fruit{words{"apple"}})
`, map[string]string{
		"apple_completion": "Result[fruit] = completed to apple (1 given, 2 recalled); no ties; heat: none",
	})
}

func TestTouchingRanksEverythingReached(t *testing.T) {
	expectValues(t, orchard+`
let small: Assembly[fruit] = write fruit using words <"red", "lemon">
let red_touch: Result[fruit] = touch(fruit, fruit{words{"red"}})
let reached: Int = red_touch.candidates.size
let banana_touch: Result[fruit] = touch(fruit, fruit{words{"banana"}, words{"sour"}})
`, map[string]string{
		// small is half covered, apple and cherry a third each: nothing competes, so no ties.
		"red_touch":    "Result[fruit] = touched small (1 of 2), apple (1 of 3), cherry (1 of 3); no ties; heat: none",
		"reached":      "Int = 3",
		"banana_touch": "Result[fruit] = touched cherry (1 of 3); no ties; heat: unexplained at fruit{8}",
	})
}

func TestAskingOnlyReads(t *testing.T) {
	program, problems := Source(orchard + `let red_completion: Result[fruit] = complete(fruit, fruit{words{"red"}})
let version: Int = red_completion.version
`)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	bindings, problem := program.Run()
	if problem != nil {
		t.Fatal(problem)
	}
	for _, binding := range bindings {
		if fruit, isVolume := binding.Value.(*value.Volume); isVolume && fruit.Version() != 2 {
			t.Errorf("asking must leave the structure exactly as it was: fruit is at version %d, not 2", fruit.Version())
		}
		if binding.Declaration.Name.Text == "version" && binding.Value.Show() != "2" {
			t.Errorf("the result should say which version answered: %s", binding.Value.Show())
		}
	}
	// And asking needs no mut: a function that only reads may ask.
	expectValues(t, orchard+"fn ask_red(fruit: Volume, labels_from: Encoder) -> Result[fruit] {\n"+
		"   return complete(fruit, fruit{labels_from{\"red\"}})\n}\n"+
		"let red_completion: Result[fruit] = ask_red(fruit, words)", map[string]string{
		"red_completion": "Result[fruit] = nothing completed; tied: apple | cherry (1 cell each); heat: contested at fruit{2}",
	})
}

func TestAResultCannotBeIgnored(t *testing.T) {
	expectProblem(t, orchard+"fn ignores(fruit: Volume, labels_from: Encoder) -> Int {\n"+
		"   let reading: Result[fruit] = complete(fruit, fruit{labels_from{\"red\"}})\n   return 1\n}",
		source.Checking, 6, 8, "reading is a result that is never used")
	// Examining it is using it.
	expectValues(t, orchard+"fn heat_of_red(fruit: Volume, labels_from: Encoder) -> Int {\n"+
		"   let reading: Result[fruit] = complete(fruit, fruit{labels_from{\"red\"}})\n   return reading.heat.total\n}\n"+
		"let red_heat: Int = heat_of_red(fruit, words)", map[string]string{"red_heat": "Int = 1"})
}

func TestAskingProblems(t *testing.T) {
	expectProblem(t, orchard+`let reading: Result[fruit] = complete(fruit)`, source.Checking, 5, 30, "complete takes a volume and a cue")
	expectProblem(t, orchard+"let other: Volume = Volume(size: 8, density: 50%)\n"+`let reading: Result[fruit] = complete(fruit, other{1})`,
		source.Checking, 6, 46, "the cue is the cells asked about, a CellSet of fruit, but this is a CellSet of other")
	expectProblem(t, orchard+"let page: Space = Space(shape: [4, 4], capacity: 1, density: 1)\n"+`let reading: Int = complete(page, page{1})`,
		source.Checking, 6, 29, "spaces hold activity, not structure")
	expectProblem(t, orchard+`let reading: Result[fruit] = complete(fruit, fruit{1})`+"\nlet best: Int = reading.best",
		source.Checking, 6, 25, "a Result has no field called best")
	expectProblem(t, orchard+`let reading: Result[fruit] = complete(fruit, fruit{1})`+"\nlet same: Bool = reading == reading",
		source.Checking, 6, 18, "can't compare Result values")
	expectProblem(t, "fn complete(count: Int) -> Int {\n   return count\n}", source.Checking, 1, 4, "one of AMP's primitives")
	expectProblem(t, orchard+`const reading: Result[fruit] = complete(fruit, fruit{1})`, source.Checking, 5, 1, "can't be a const")
}

func TestTiedAssembliesCanBeExamined(t *testing.T) {
	values := run(t, orchard+`let red_completion: Result[fruit] = complete(fruit, fruit{words{"red"}})
let rivals: List[Assembly[fruit]] = red_completion.ties
let first_rival: Assembly[fruit] = rivals[1]
let first_rival_cells: CellSet[fruit] = first_rival.cells
`)
	if values["first_rival_cells"] != "CellSet[fruit] = fruit{1, 2, 3}" || !strings.HasPrefix(values["rivals"], "List[Assembly[fruit]] = [assembly 1 of fruit") {
		t.Errorf("the rivals held in a tie should be examinable, got %v", values)
	}
}

func TestATieReportsTheSupportThatTied(t *testing.T) {
	// apple is fixed and settles red first; cherry and lemon then compete for
	// sour alone, a cell each, though cherry has red too.
	expectValues(t, `const words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour lemon yellow")
let fruit: Volume = Volume(size: 64, density: 2% to 10%)
let apple: Assembly[fruit] = write fruit using words <"apple", "red", "sweet"> fixed
let cherry: Assembly[fruit] = write fruit using words <"cherry", "red", "sour">
let lemon: Assembly[fruit] = write fruit using words <"lemon", "yellow", "sour">
let red_and_sour: Result[fruit] = complete(fruit, fruit{words{"red"}, words{"sour"}})
`, map[string]string{
		"red_and_sour": "Result[fruit] = settled apple (1 given, 2 recalled); tied: cherry | lemon (1 cell each); heat: contested at fruit{5}",
	})
}
