package check

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/eval"
	"github.com/sebjwallace/associative-memory-programming/internal/source"
)

// outcomesOf checks and runs a program's tests, and gives each outcome in a
// line: the test's name, then passed, or each failure, or what stopped it.
func outcomesOf(t *testing.T, text string) []string {
	t.Helper()
	program, problems := Source(text)
	if len(problems) > 0 {
		t.Fatalf("unexpected problems in\n%s\n%v", text, problems)
	}
	_, _, outcomes := program.Test()
	var lines []string
	for _, outcome := range outcomes {
		line := outcome.Test.Title() + ": "
		switch {
		case outcome.Passed():
			line += "passed"
		case outcome.NotRun != "":
			line += "not run, " + outcome.NotRun
		case outcome.Problem != nil:
			line += "stopped, " + outcome.Problem.Describe()
		default:
			var failures []string
			for _, failure := range outcome.Failures {
				failures = append(failures, failure.Expect.Start().String()+" "+failure.Detail)
			}
			line += "failed, " + strings.Join(failures, "; ")
		}
		lines = append(lines, line)
	}
	return lines
}

func expectOutcomes(t *testing.T, text string, expected ...string) {
	t.Helper()
	found := outcomesOf(t, text)
	if strings.Join(found, "\n") != strings.Join(expected, "\n") {
		t.Errorf("outcomes:\n%s\nexpected:\n%s", strings.Join(found, "\n"), strings.Join(expected, "\n"))
	}
}

// The tests of chapter 11.3.
const testedOrchard = orchard + `
test "apple and cherry share red" {
   let shared: CellSet[fruit] = apple.cells & cherry.cells
   expect shared == fruit{words{"red"}}
}

test "a known fruit is cool" {
   let apple_completion: Result[fruit] = complete(fruit, fruit{words{"apple"}})
   expect apple_completion.heat.total == 0
}
`

func TestTestsPass(t *testing.T) {
	expectOutcomes(t, testedOrchard, "apple and cherry share red: passed", "a known fruit is cool: passed")
}

func TestAFailedExpectSaysWhatWasFound(t *testing.T) {
	expectOutcomes(t, orchard+`
test "red settles" {
   let red_completion: Result[fruit] = complete(fruit, fruit{words{"red"}})
   expect red_completion.settled
   expect red_completion.ties.size == 0
   expect red_completion.heat.contested == fruit{}
}
`, `red settles: failed, line 8, col 4 it is false; line 9, col 4 the left side is 2, and the right side is 0; `+
		`line 10, col 4 the left side is fruit{2}, and the right side is fruit{}`)
}

func TestTestsCanSayWhereHeatAndTiesMustBe(t *testing.T) {
	expectOutcomes(t, orchard+`
test "red is held open between apple and cherry" {
   let red_completion: Result[fruit] = complete(fruit, fruit{words{"red"}})
   expect red_completion.ties.size == 2
   expect red_completion.heat.contested == fruit{words{"red"}}
   expect red_completion.heat.unexplained == fruit{}
   expect fruit{words{"red"}} in red_completion.ties[1].cells
}
`, "red is held open between apple and cherry: passed")
}

func TestATestRunsWhereItIsWritten(t *testing.T) {
	// The first test runs before lemon is written, the second after.
	expectOutcomes(t, orchard+`
test "lemon is not known yet" {
   let yellow: Result[fruit] = complete(fruit, fruit{words{"yellow"}})
   expect yellow.heat.unexplained == fruit{words{"yellow"}}
}

let lemon: Assembly[fruit] = write fruit using words <"lemon", "yellow", "sour">

test "lemon is known now" {
   let yellow: Result[fruit] = complete(fruit, fruit{words{"yellow"}})
   expect yellow.settled
}
`, "lemon is not known yet: passed", "lemon is known now: passed")
}

func TestATestSeesOnlyWhatIsAboveIt(t *testing.T) {
	expectProblem(t, orchard+"test \"too early\" {\n   expect lemon.size == 3\n}\n"+
		`let lemon: Assembly[fruit] = write fruit using words <"lemon", "yellow">`, source.Checking, 6, 11,
		"lemon is declared below this test, on line 8: a test sees what is declared above it")
}

func TestATestOnlyReadsTheProgramsVolumes(t *testing.T) {
	expectProblem(t, orchard+"test \"writes\" {\n   let extra: Assembly[fruit] = write fruit using words <\"lemon\">\n   expect extra.size == 1\n}",
		source.Checking, 6, 39, "a test only reads the program's volumes, so it can't write into fruit")
	expectProblem(t, "fn learn(fruit: mut Volume) -> Assembly[fruit] {\n   return write fruit <fruit{1}>\n}\n"+orchard+
		"test \"learns\" {\n   let extra: Assembly[fruit] = learn(fruit)\n   expect extra.size == 1\n}", source.Checking, 9, 39,
		"learn writes to fruit (its parameter fruit is marked mut), but a test only reads the program's volumes")
	// A volume the test makes itself is its own to write to.
	expectOutcomes(t, orchard+`
test "a scratch volume can be written" {
   let scratch: Volume = Volume(size: 8, density: 50%)
   let first: Assembly[scratch] = write scratch <scratch{1, 2}>
   expect complete(scratch, scratch{1}).settled
}
`, "a scratch volume can be written: passed")
}

func TestATestThatStopsSaysWhy(t *testing.T) {
	expectOutcomes(t, orchard+`
test "an index too far" {
   let far: Int = 60 + 10
   expect fruit{far}.size == 1
}
`, "an index too far: stopped, line 8, col 17: index 70 is outside fruit (1..64)")
}

func TestTestsAfterTheProgramStopsDoNotRun(t *testing.T) {
	expectOutcomes(t, orchard+`
test "before" {
   expect fruit.size == 64
}

let far: Int = 60 + 10
let beyond: CellSet[fruit] = fruit{far}

test "after" {
   expect beyond.size == 1
}
`, "before: passed", "after: not run, the program stopped on line 11, before this test")
}

func TestTestProblems(t *testing.T) {
	expectProblem(t, orchard+"test \"nothing\" {\n   let size: Int = fruit.size\n}", source.Checking, 5, 1, `test "nothing" checks nothing`)
	expectProblem(t, orchard+"test \"same\" {\n   expect fruit.size == 64\n}\ntest \"same\" {\n   expect fruit.size == 64\n}",
		source.Checking, 8, 6, `a test called "same" is already written, on line 5`)
	expectProblem(t, orchard+"test \"a number\" {\n   expect fruit.size\n}", source.Checking, 6, 11, "expect states what must hold, a Bool, but this is an Int")
	expectProblem(t, orchard+"test \"ignored\" {\n   let reading: Result[fruit] = complete(fruit, fruit{1})\n   expect fruit.size == 64\n}",
		source.Checking, 6, 8, "reading is a result that is never used")
	expectProblem(t, orchard+"test \"redeclares\" {\n   let fruit: Int = 1\n   expect fruit == 1\n}", source.Checking, 6, 8, "fruit is already declared")
	expectProblem(t, orchard+"expect fruit.size == 64", source.Parsing, 5, 1, "expect states what a test checks, so it belongs inside a test")
	expectProblem(t, orchard+"test \"returns\" {\n   return 1\n}", source.Parsing, 6, 4, "a test returns nothing")
	expectProblem(t, orchard+"test \"two\" {\n   expect fruit.size == 64 64\n}", source.Parsing, 6, 28, "what is expected should end here")
}

func TestRunningIgnoresTests(t *testing.T) {
	// :run and :debug run the program; tests run only when asked for.
	program, problems := Source(testedOrchard)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	bindings, problem := program.Run()
	if problem != nil || len(bindings) != 4 {
		t.Errorf("running should give the program's four values, and nothing from its tests: %d, %v", len(bindings), problem)
	}
	var outcomes []eval.TestOutcome
	_, _, outcomes = program.Test()
	if len(outcomes) != 2 {
		t.Errorf("both tests should run when tests are asked for")
	}
}
