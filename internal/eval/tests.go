package eval

import (
	"fmt"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// Tests (chapter 11). A test runs where it is written: after the
// declarations above it, on the program as it stands then. It only reads the
// program's volumes, so running it changes nothing the code after it sees.

// TestCase is a checked test, and how many of the program's declarations run
// before it.
type TestCase struct {
	Test  *syntax.Test
	After int
}

// TestOutcome is how a test went: passed when nothing failed and nothing
// stopped it.
type TestOutcome struct {
	Test     *syntax.Test
	Failures []Failure       // every expect that didn't hold, in order
	Problem  *source.Problem // what stopped the test, if something did
	NotRun   string          // why the test couldn't run, if it couldn't
}

// Passed reports whether every expect held.
func (outcome TestOutcome) Passed() bool {
	return len(outcome.Failures) == 0 && outcome.Problem == nil && outcome.NotRun == ""
}

// Failure is an expect that didn't hold, and what was found instead.
type Failure struct {
	Expect *syntax.Expect
	Detail string // what each side was, for a comparison
}

var comparisons = map[value.Operator]bool{
	value.Equal: true, value.NotEqual: true, value.Less: true, value.LessEqual: true,
	value.Greater: true, value.GreaterEqual: true, value.In: true,
}

// RunTests runs the program, and each test in its place. The program's own
// run is exactly as Run gives it: tests only read.
func RunTests(declarations []Binding, functions Functions, tests []TestCase) ([]Binding, *source.Problem, []TestOutcome) {
	var outcomes []TestOutcome
	next := 0
	runDue := func(done int, scope Scope) {
		for next < len(tests) && tests[next].After <= done {
			outcomes = append(outcomes, runTest(tests[next].Test, scope))
			next++
		}
	}
	bindings, problem := runWith(declarations, functions, nil, runDue)
	for ; next < len(tests); next++ {
		outcomes = append(outcomes, TestOutcome{Test: tests[next].Test,
			NotRun: fmt.Sprintf("the program stopped on line %d, before this test", problem.Start.Line)})
	}
	return bindings, problem, outcomes
}

// runTest runs one test, in a scope of its own that sees the program's values
// so far.
func runTest(test *syntax.Test, program Scope) TestOutcome {
	outcome := TestOutcome{Test: test}
	scope := Scope{Values: Values{}, Functions: program.Functions, Constants: program.Constants,
		function: "test " + test.Name.Text, callLine: test.Start().Line}
	for name, shown := range program.Values {
		scope.Values[name] = shown
	}
	for _, statement := range test.Body {
		if statement.Let != nil {
			worked, problem := Expr(statement.Let.Value, scope)
			if problem != nil {
				outcome.Problem = problem
				return outcome
			}
			scope.Values[statement.Let.Name.Text] = bind(statement.Let, worked)
			continue
		}
		held, detail, problem := expectation(statement.Expect.Value, scope)
		if problem != nil {
			outcome.Problem = problem
			return outcome
		}
		if !held {
			outcome.Failures = append(outcome.Failures, Failure{Expect: statement.Expect, Detail: detail})
		}
	}
	return outcome
}

// expectation works out what an expect states, and when it doesn't hold, says
// what was found: both sides, for a comparison.
func expectation(expr syntax.Expr, scope Scope) (bool, string, *source.Problem) {
	if binary, isBinary := expr.(*syntax.Binary); isBinary && comparisons[OperatorOf(binary.Operator)] {
		left, problem := Expr(binary.Left, scope)
		if problem != nil {
			return false, "", problem
		}
		right, problem := Expr(binary.Right, scope)
		if problem != nil {
			return false, "", problem
		}
		held, failure := value.Binary(OperatorOf(binary.Operator), left, right)
		if failure != nil {
			return false, "", problemAt(expr, failure.Error())
		}
		return held.(value.Bool).Truth(), fmt.Sprintf("the left side is %s, and the right side is %s", left.Show(), right.Show()), nil
	}
	held, problem := Expr(expr, scope)
	if problem != nil {
		return false, "", problem
	}
	return held.(value.Bool).Truth(), "it is false", nil
}
