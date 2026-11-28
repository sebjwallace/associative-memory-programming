package check

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
)

// run checks and runs a program that should have no problems, and gives each
// name's value as AMT shows it.
func run(t *testing.T, text string) map[string]string {
	t.Helper()
	program, problems := Source(text)
	if len(problems) > 0 {
		t.Fatalf("unexpected problems in\n%s\n%v", text, problems)
	}
	bindings, problem := program.Run()
	if problem != nil {
		t.Fatalf("unexpected problem running\n%s\n%v", text, problem)
	}
	shown := map[string]string{}
	for _, binding := range bindings {
		shown[binding.Declaration.Name.Text] = binding.Type.String() + " = " + binding.Value.Show()
	}
	return shown
}

func expectValues(t *testing.T, text string, expected map[string]string) {
	t.Helper()
	found := run(t, text)
	for name, want := range expected {
		if found[name] != want {
			t.Errorf("%s is %q, expected %q", name, found[name], want)
		}
	}
}

// expectProblem checks that a program has exactly one problem, found at the
// given stage, line and column, whose message mentions the given words.
func expectProblem(t *testing.T, text string, stage source.Stage, line, col int, words string) {
	t.Helper()
	_, problems := Source(text)
	if len(problems) != 1 {
		t.Fatalf("expected one problem in\n%s\ngot %v", text, problems)
	}
	problem := problems[0]
	if problem.Stage != stage || problem.Start.Line != line || problem.Start.Col != col ||
		!strings.Contains(problem.Message, words) {
		t.Errorf("in\n%s\ngot %s problem %q, expected a %s problem at line %d col %d mentioning %q",
			text, problem.Stage, problem.Describe(), stage, line, col, words)
	}
}

func TestLiteralsOfEachType(t *testing.T) {
	expectValues(t, `
let fruit_count: Int = 200
let share: Ratio = 2%
let tenth: Ratio = Ratio(1, 10)
let third: Ratio = Ratio(1, 3)
let fruit_text: Text = "apple red sweet"
let ripe: Bool = true
`, map[string]string{
		"fruit_count": "Int = 200",
		"share":       "Ratio = 1/50 (2%)",
		"tenth":       "Ratio = 1/10 (10%)",
		"third":       "Ratio = 1/3",
		"fruit_text":  `Text = "apple red sweet"`,
		"ripe":        "Bool = true",
	})
}

func TestArithmeticIsExact(t *testing.T) {
	expectValues(t, `
const cells_per_word: Int = 4
const fruit_count: Int = 200
let fruit_cells: Int = fruit_count * cells_per_word
let balance: Int = 2 + 3 * 4 - (10 - 4)
let below_zero: Int = -fruit_count + 1
let share: Ratio = 1% + Ratio(1, 3) * 3% / 2%
let huge: Int = 1000000000000 * 1000000000000 * 1000000000000
`, map[string]string{
		"fruit_cells": "Int = 800",
		"balance":     "Int = 8",
		"below_zero":  "Int = -199",
		"share":       "Ratio = 51/100 (51%)",
		"huge":        "Int = 1000000000000000000000000000000000000",
	})
}

func TestComparisons(t *testing.T) {
	expectValues(t, `
let more_apples: Bool = 3 > 2
let same_share: Bool = 2% == Ratio(1, 50)
let different_fruit: Bool = "apple" != "lemon"
let both_ripe: Bool = true == true
let small: Bool = Ratio(1, 3) <= 33%
`, map[string]string{
		"more_apples":     "Bool = true",
		"same_share":      "Bool = true",
		"different_fruit": "Bool = true",
		"both_ripe":       "Bool = true",
		"small":           "Bool = false",
	})
}

func TestCommentsAreIgnored(t *testing.T) {
	expectValues(t, "// counts\nlet apple_count: Int = 3 // three apples\n// done\n",
		map[string]string{"apple_count": "Int = 3"})
}

func TestTypeProblems(t *testing.T) {
	expectProblem(t, `let fruit_count: Int = "two hundred"`, source.Checking, 1, 24, "declared as Int, but its value is a Text")
	expectProblem(t, `let share: Ratio = 1 + 2%`, source.Checking, 1, 20, "Ratio(n, 1)")
	expectProblem(t, `let half: Int = 1 / 2`, source.Checking, 1, 17, "can't divide Ints")
	expectProblem(t, `let joined: Text = "apple" + "red"`, source.Checking, 1, 20, "can't add Text values")
	expectProblem(t, `let ordered: Bool = "apple" < "lemon"`, source.Checking, 1, 21, "only numbers are ordered")
	expectProblem(t, `let wrong: Bool = -true`, source.Checking, 1, 19, "only numbers have a sign")
	expectProblem(t, `let share: Ratio = Ratio(1, 2%)`, source.Checking, 1, 29, "made from two Ints")
	expectProblem(t, `let share: Ratio = Ratio(1)`, source.Checking, 1, 20, "takes two Ints")
	expectProblem(t, `let share: Ratio = Ratio(top: 1, 2)`, source.Checking, 1, 26, "no labels")
}

func TestTypesNotBuiltYetAreExplained(t *testing.T) {
	expectProblem(t, `let fruit_result: Result = 1`, source.Checking, 1, 19, "a Result belongs to one volume, written in brackets: Result[fruit]")
	expectProblem(t, `let model: HeatModel = 1`, source.Checking, 1, 12, "heat models aren't built yet")
	expectProblem(t, `let fruit: Fruit = 1`, source.Checking, 1, 12, "no type called Fruit")
	expectProblem(t, `let fruit: Int = Assembly(1)`, source.Checking, 1, 18, "an assembly is structure written into a volume")
	expectProblem(t, `let fruit: Int = Heat(1)`, source.Checking, 1, 18, "there is no type called Heat to make")
	expectProblem(t, `let size: Int[fruit] = 1`, source.Checking, 1, 11, "Int has no parameters")
}

func TestNameProblems(t *testing.T) {
	expectProblem(t, "let apple: Int = 1\nlet apple: Int = 2", source.Checking, 2, 5, "already declared on line 1")
	expectProblem(t, "let total: Int = apple_count + 1\nlet apple_count: Int = 2", source.Checking, 1, 18, "before it is declared, on line 2")
	expectProblem(t, "let total: Int = plum_count", source.Checking, 1, 18, "nothing called plum_count")
	expectProblem(t, "let total: Int = total + 1", source.Checking, 1, 18, "its own declaration")
	expectProblem(t, "let apple_count: Int = 2\nconst total: Int = apple_count", source.Checking, 2, 20, "can only use other consts")
}

func TestOneProblemDoesNotCascade(t *testing.T) {
	// fruit_count's type is wrong, so it has no type: total, which uses it,
	// should not be reported as well.
	_, problems := Source("let fruit_count: Int = true\nlet total: Int = fruit_count + 1")
	if len(problems) != 1 {
		t.Errorf("expected only the first problem, got %v", problems)
	}
}

func TestConstantsAreWorkedOutBeforeRunning(t *testing.T) {
	expectProblem(t, "const nothing: Ratio = 1% - 1%\nconst broken: Ratio = 2% / nothing", source.Evaluating, 2, 23,
		"found before running, because broken is a const")
	expectProblem(t, "const share: Ratio = Ratio(1, 0)", source.Evaluating, 1, 22, "can't be 0")
}

func TestRunningStopsAtTheFirstFailure(t *testing.T) {
	program, problems := Source("let nothing: Ratio = 0%\nlet apple_count: Int = 3\nlet broken: Ratio = 1% / nothing\nlet after: Int = 1")
	if len(problems) > 0 {
		t.Fatalf("unexpected problems before running: %v", problems)
	}
	bindings, problem := program.Run()
	if problem == nil || problem.Start.Line != 3 || !strings.Contains(problem.Message, "can't divide 1/100 (1%) by 0") {
		t.Fatalf("expected a division by zero on line 3, got %v", problem)
	}
	if len(bindings) != 2 {
		t.Errorf("the two values before the failure should have been worked out, got %d", len(bindings))
	}
}

func TestParseProblems(t *testing.T) {
	expectProblem(t, "let apple_count = 3", source.Parsing, 1, 17, "every value's type is written out")
	expectProblem(t, "let Apple: Int = 3", source.Parsing, 1, 5, "written like a type")
	expectProblem(t, "let apple_count: Int = 3 4", source.Parsing, 1, 26, "should end here")
	expectProblem(t, "let apple_count: Int = (3 + 4", source.Parsing, 1, 30, "expected ) to close")
	expectProblem(t, "let small: Bool = 1 < 2 < 3", source.Parsing, 1, 25, "can't be chained")
	expectProblem(t, "test apple_count { }", source.Parsing, 1, 6, "expected the test's name, in quotes")
	expectProblem(t, "apple_count", source.Parsing, 1, 1, "expected a declaration")
	expectProblem(t, "let apple: Int = (1){3}", source.Parsing, 1, 21, "written straight after the volume's name")
	expectProblem(t, "let share: Ratio = 2% to 10% to 20%", source.Parsing, 1, 30, "a range has two ends")
	expectProblem(t, "let apple: Int = Int", source.Parsing, 1, 18, "is a type, not a value")
}

func TestReadingResumesAfterAProblem(t *testing.T) {
	text := "let broken: Int = = 1\nfn find() -> Int {\n   let inner: Int = 1\n}\nlet apple_count: Int = 3"
	program, problems := Source(text)
	if len(problems) != 2 {
		t.Fatalf("expected two problems (the broken let, and fn), got %v", problems)
	}
	if len(program.Declarations) != 1 || program.Declarations[0].Syntax.Name.Text != "apple_count" {
		t.Errorf("the declaration after the problems should still be read")
	}
}

func TestLexProblemsAreNotRepeatedByTheParser(t *testing.T) {
	_, problems := Source("let half: Ratio = 0.5\nlet apple_count: Int = 3")
	if len(problems) != 1 || problems[0].Stage != source.Lexing {
		t.Errorf("expected only the lexer's problem, got %v", problems)
	}
}

func TestFunctions(t *testing.T) {
	expectValues(t, `
const cells_per_word: Int = 4

// A function can be called before it is declared.
let fruit_cells: Int = cells_for(200)
let share: Ratio = share_of(3, 4)
let both_red: Bool = same_colour("red", "red")

fn cells_for(fruit_count: Int) -> Int {
   return fruit_count * cells_per_word
}

fn share_of(part: Int, whole: Int) -> Ratio {
   let exact_share: Ratio = Ratio(part, whole)
   let as_percent: Ratio = exact_share * Ratio(1, 1)
   return as_percent
}

fn same_colour(first_colour: Text, second_colour: Text) -> Bool {
   return first_colour == second_colour
}

fn double_cells(fruit_count: Int) -> Int {
   return cells_for(fruit_count) * 2
}

let doubled: Int = double_cells(10)
`, map[string]string{
		"fruit_cells": "Int = 800",
		"share":       "Ratio = 3/4 (75%)",
		"both_red":    "Bool = true",
		"doubled":     "Int = 80",
	})
}

func TestFunctionProblems(t *testing.T) {
	const double = "fn double(count: Int) -> Int {\n   return count * 2\n}\n"
	expectProblem(t, double+"let total: Int = double(1, 2)", source.Checking, 4, 18, "double takes 1 value (count: Int), but this call gives 2")
	expectProblem(t, double+"let total: Int = double(2%)", source.Checking, 4, 25, "double's parameter count is an Int, but this is a Ratio")
	expectProblem(t, double+"let total: Ratio = double(2)", source.Checking, 4, 20, "declared as Ratio, but its value is an Int")
	expectProblem(t, double+"let total: Int = double(amount: 2)", source.Checking, 4, 25, "labels must match the parameters")
	expectProblem(t, double+"let total: Int = double", source.Checking, 4, 18, "double is a function: to use it, call it")
	expectProblem(t, double+"const total: Int = double(2)", source.Checking, 4, 20, "consts can't call functions yet")
	expectProblem(t, double+"fn double(count: Int) -> Int {\n   return count\n}", source.Checking, 4, 4, "already declared on line 1")
	expectProblem(t, double+"let double: Int = 2", source.Checking, 4, 5, "already the name of a function")
	expectProblem(t, "let total: Int = halve(2)", source.Checking, 1, 18, "no function called halve")

	expectProblem(t, "fn double(count: Int) -> Int {\n   return count * 2%\n}", source.Checking, 2, 11, "can't multiply an Int and a Ratio")
	expectProblem(t, "fn double(count: Int) -> Ratio {\n   return count * 2\n}", source.Checking, 2, 11, "double returns a Ratio, but this is an Int")
	expectProblem(t, "let apple_count: Int = 3\nfn double(count: Int) -> Int {\n   return apple_count * 2\n}", source.Checking, 3, 11,
		"pass it in as a parameter")
	expectProblem(t, "fn double(count: Int, count: Int) -> Int {\n   return count\n}", source.Checking, 1, 23, "two parameters called count")
	expectProblem(t, "const count: Int = 1\nfn double(count: Int) -> Int {\n   return count\n}", source.Checking, 2, 11, "already the name of a const")
	expectProblem(t, "fn double(count: mut Int) -> Int {\n   return count\n}", source.Checking, 1, 18, "mut marks a volume")
	expectProblem(t, "fn double(count: Int) -> Int {\n   let total: Int = later + 1\n   let later: Int = 2\n   return total\n}",
		source.Checking, 2, 21, "before it is declared, on line 3")
}

func TestFunctionsCantRepeatYet(t *testing.T) {
	expectProblem(t, "fn forever(count: Int) -> Int {\n   return forever(count)\n}", source.Checking, 2, 11,
		"forever goes round in a loop (forever calls forever)")
	expectProblem(t, "fn ping(count: Int) -> Int {\n   return pong(count)\n}\nfn pong(count: Int) -> Int {\n   return ping(count)\n}",
		source.Checking, 5, 11, "(ping calls pong calls ping)")
}

func TestFunctionParseProblems(t *testing.T) {
	expectProblem(t, "fn double(count: Int) -> Int {\n   let total: Int = count * 2\n}", source.Parsing, 3, 1, "ends without returning a value")
	expectProblem(t, "fn double(count: Int) -> Int {\n   return count\n   let after: Int = 1\n}", source.Parsing, 3, 4, "nothing can follow it")
	expectProblem(t, "fn double(count) -> Int {\n   return count\n}", source.Parsing, 1, 16, "every parameter's type is written out")
	expectProblem(t, "fn double(count: Int) {\n   return count\n}", source.Parsing, 1, 23, "every return type is written out")
	expectProblem(t, "fn double(count: Int) -> Int {\n   const two: Int = 2\n   return count\n}", source.Parsing, 2, 4, "a const belongs at the top")
	expectProblem(t, "fn Double(count: Int) -> Int {\n   return count\n}", source.Parsing, 1, 4, "named as actions")
}

func TestABrokenFunctionIsSkippedWhole(t *testing.T) {
	text := "fn double(count: Int) -> Int {\n   let total: Int = = 2\n   let more: Int = 1\n   return total\n}\nlet apple_count: Int = 3"
	program, problems := Source(text)
	if len(problems) != 1 {
		t.Fatalf("expected one problem, got %v", problems)
	}
	if len(program.Declarations) != 1 || program.Declarations[0].Syntax.Name.Text != "apple_count" {
		t.Errorf("the declaration after the broken function should still be read")
	}
}

func TestFailuresInsideFunctionsStopTheRun(t *testing.T) {
	program, problems := Source("fn share_of(part: Int, whole: Int) -> Ratio {\n   return Ratio(part, whole)\n}\nlet share: Ratio = share_of(1, 0)")
	if len(problems) > 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	_, problem := program.Run()
	if problem == nil || problem.Start.Line != 2 || !strings.Contains(problem.Message, "can't be 0") {
		t.Errorf("expected the failure inside share_of, on line 2, got %v", problem)
	}
}
