package check

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

const fruitToWrite = fruitWords + fruitVolume

func TestWritingAssemblies(t *testing.T) {
	expectValues(t, fruitToWrite+`
let apple: Assembly[fruit] = write fruit using words <"apple", "red", "sweet"> fixed
let cherry: Assembly[fruit] = write fruit using words <"cherry", "red", "sour">
let red_things: Assembly[fruit] = write fruit <apple.cells & cherry.cells>
let lemon: Assembly[fruit] = write fruit <words.encode("lemon yellow sour")>
let mixed: Assembly[fruit] = write fruit <words{"apple"}, fruit{60}>
let apple_cells: CellSet[fruit] = apple.cells
let apple_is_fixed: Bool = apple.fixed
let cherry_is_fixed: Bool = cherry.fixed
let apple_size: Int = apple.size
let apple_source: Source = apple.source
`, map[string]string{
		"apple":           "Assembly[fruit] = assembly 1 of fruit: fruit{1, 2, 3}, fixed, written on line 4",
		"cherry":          "Assembly[fruit] = assembly 2 of fruit: fruit{2, 4, 5}, written on line 5",
		"red_things":      "Assembly[fruit] = assembly 3 of fruit: fruit{2}, written on line 6",
		"lemon":           "Assembly[fruit] = assembly 4 of fruit: fruit{5, 6, 7}, written on line 7",
		"mixed":           "Assembly[fruit] = assembly 5 of fruit: fruit{1, 60}, written on line 8",
		"apple_cells":     "CellSet[fruit] = fruit{1, 2, 3}",
		"apple_is_fixed":  "Bool = true",
		"cherry_is_fixed": "Bool = false",
		"apple_size":      "Int = 3",
		"apple_source":    "Source = written on line 4",
	})
}

func TestStructureIsOnlyEverAdded(t *testing.T) {
	program, problems := Source(fruitToWrite + `
let apple: Assembly[fruit] = write fruit using words <"apple", "red", "sweet">
let apple_again: Assembly[fruit] = write fruit using words <"apple", "red", "sweet">
`)
	if len(problems) > 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	bindings, problem := program.Run()
	if problem != nil {
		t.Fatal(problem)
	}
	var fruit *value.Volume
	for _, binding := range bindings {
		if volume, isVolume := binding.Value.(*value.Volume); isVolume {
			fruit = volume
		}
	}
	// Writing the same cells again is new structure, competing with the old; the
	// old is never changed, and the structure at each version can be read back.
	if fruit.Version() != 2 || len(fruit.Structure(1)) != 1 || len(fruit.Structure(0)) != 0 {
		t.Errorf("fruit should hold two assemblies, readable as of each version: version %d", fruit.Version())
	}
	if first := fruit.Structure(2)[0]; first.Number != 1 || first.Source.Line != 4 {
		t.Errorf("the first assembly should be unchanged by the second: %s", first.Show())
	}
}

func TestOnlyMarkedVolumesCanBeWritten(t *testing.T) {
	const reads = "fn find_apple(fruit: Volume, labels_from: Encoder) -> Assembly[fruit] {\n" +
		"   return write fruit using labels_from <\"apple\">\n}\n"
	expectProblem(t, reads, source.Checking, 2, 17, "find_apple may only read fruit: to write to it, mark the parameter mut")

	const learns = "fn learn_apple(fruit: mut Volume, labels_from: Encoder) -> Assembly[fruit] {\n" +
		"   return write fruit using labels_from <\"apple\">\n}\n"
	expectValues(t, learns+fruitToWrite+"let apple: Assembly[fruit] = learn_apple(fruit, words)", map[string]string{
		"apple": "Assembly[fruit] = assembly 1 of fruit: fruit{1}, written on line 2, in learn_apple (called on line 6)",
	})

	// Calling a function that writes, from one that may only read, is writing too.
	expectProblem(t, learns+"fn asks(fruit: Volume, labels_from: Encoder) -> Assembly[fruit] {\n   return learn_apple(fruit, labels_from)\n}",
		source.Checking, 5, 23, "learn_apple writes to fruit (its parameter fruit is marked mut), so fruit must be one asks may write to")
	expectValues(t, learns+"fn learns_too(fruit: mut Volume, labels_from: Encoder) -> Assembly[fruit] {\n   return learn_apple(fruit, labels_from)\n}\n"+
		fruitToWrite+"let apple: Assembly[fruit] = learns_too(fruit, words)", map[string]string{
		"apple": "Assembly[fruit] = assembly 1 of fruit: fruit{1}, written on line 2, in learn_apple (called on line 5)",
	})
}

func TestAFunctionMayWriteToAVolumeItMakes(t *testing.T) {
	expectValues(t, fruitWords+`
fn scratch_assembly(labels_from: Encoder) -> Int {
   let scratch: Volume = Volume(size: 16, density: 25%)
   let apple: Assembly[scratch] = write scratch using labels_from <"apple", "red">
   return apple.size
}

let scratch_size: Int = scratch_assembly(words)
`, map[string]string{"scratch_size": "Int = 2"})
}

func TestWriteProblems(t *testing.T) {
	expectProblem(t, fruitToWrite+`let apple: Assembly[fruit] = write fruit <"apple">`, source.Checking, 3, 43,
		`say which encoder the label "apple" comes from`)
	expectProblem(t, fruitToWrite+`let apple: Assembly[fruit] = write fruit using words <"plum">`, source.Checking, 3, 55,
		`"plum" is not one of the encoder's labels`)
	expectProblem(t, fruitToWrite+`let apple: Assembly[fruit] = write fruit using fruit <"apple">`, source.Checking, 3, 48,
		"using names the encoder the labels come from, but fruit is a Volume")
	expectProblem(t, fruitToWrite+"let other: Volume = Volume(size: 8, density: 50%)\nlet apple: Assembly[fruit] = write fruit <other{1}>",
		source.Checking, 4, 43, "an assembly of fruit binds cells of fruit, but this is a CellSet of other")
	expectProblem(t, fruitToWrite+"let apple: Assembly[fruit] = write fruit <3>", source.Checking, 3, 43,
		"an assembly binds labels, encodings or cells of fruit, but this is an Int")
	expectProblem(t, fruitToWrite+"let apple: Assembly[fruit] = write fruit <>", source.Parsing, 3, 43, "an assembly binds cells")
	expectProblem(t, fruitToWrite+`let apple: Assembly[fruit] = write fruit using words <"apple", "red"`, source.Parsing, 3, 69,
		"expected , or > in the assembly")
	expectProblem(t, "let page: Space = Space(shape: [4, 4], capacity: 1, density: 1)\nlet drawn: Int = write page <page.at(1, 1)>",
		source.Checking, 2, 24, "spaces hold activity, not structure")
	expectProblem(t, fruitToWrite+`const apple: Assembly[fruit] = write fruit using words <"apple">`, source.Checking, 3, 1, "can't be a const")
	expectProblem(t, fruitToWrite+`let apple: Assembly[fruit] = write fruit using words <"apple">`+"\n"+`let same: Bool = apple == apple`,
		source.Checking, 4, 18, "can't compare Assembly values")
	expectProblem(t, fruitToWrite+`let apple: Assembly[fruit] = write fruit using words <"apple">`+"\nlet colour: Int = apple.colour",
		source.Checking, 4, 25, "an Assembly has no field called colour")
}

// runProblem runs a program with no problems before running, and gives the
// problem that stopped it.
func runProblem(t *testing.T, text string) *source.Problem {
	t.Helper()
	program, problems := Source(text)
	if len(problems) > 0 {
		t.Fatalf("unexpected problems before running: %v", problems)
	}
	_, problem := program.Run()
	if problem == nil {
		t.Fatalf("expected the run to stop with a problem:\n%s", text)
	}
	return problem
}

func TestAnAssemblyMustBindCellsItCanBringBack(t *testing.T) {
	// Cells of a volume are only known when the program runs, so these are found then.
	if problem := runProblem(t, fruitToWrite+"let none: Assembly[fruit] = write fruit <fruit{}>"); !strings.Contains(problem.Message,
		"this one would bind none") {
		t.Errorf("an assembly of no cells should be refused: %v", problem)
	}
	// fruit has 64 cells and rises to 10%: at most 6 can be active at once.
	if problem := runProblem(t, fruitToWrite+"let big: Assembly[fruit] = write fruit <fruit{1, 2, 3, 4, 5, 6, 7}>"); !strings.Contains(
		problem.Message, "would bind 7 cells, but at most 6 of fruit's cells can be active at once") {
		t.Errorf("an assembly bigger than the volume's highest density should be refused: %v", problem)
	}
	// Labels of a const encoder are known before running, so this is found before.
	expectProblem(t, fruitToWrite+`let big: Assembly[fruit] = write fruit using words <"apple", "red", "sweet", "cherry", "sour", "lemon", "yellow">`,
		source.Checking, 3, 28, "would bind 7 cells, but at most 6 of fruit's cells can be active at once")
}
