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
		shown[binding.Declaration.Name.Text] = string(binding.Type) + " = " + binding.Value.Show()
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
	expectProblem(t, `let fruit: Volume = 1`, source.Checking, 1, 12, "volumes aren't built yet")
	expectProblem(t, `let fruit: Fruit = 1`, source.Checking, 1, 12, "no type called Fruit")
	expectProblem(t, `let fruit: Int = Volume(size: 64)`, source.Checking, 1, 18, "volumes aren't built yet")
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
	expectProblem(t, "fn find() -> Int { return 1 }", source.Parsing, 1, 1, "fn isn't built yet")
	expectProblem(t, "apple_count", source.Parsing, 1, 1, "expected a declaration")
	expectProblem(t, "let apple: Int = fruit{3}", source.Parsing, 1, 23, "picks cells in a volume")
	expectProblem(t, "let share: Ratio = 2% to 10%", source.Parsing, 1, 23, "comes with volumes")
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
