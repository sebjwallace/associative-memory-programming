package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/eval"
)

const tracedProgram = `const cells_per_word: Int = 4
let apple_count: Int = 3

fn cells_for(word_count: Int) -> Int {
   let total: Int = word_count * cells_per_word
   return total
}

let apple_cells: Int = cells_for(apple_count)
let doubled: Int = apple_cells * 2
`

func traceOf(t *testing.T, text string) *eval.Trace {
	t.Helper()
	program, problems := Source(text)
	if len(problems) > 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	return program.Trace()
}

// describePoint gives a point as "kind line name depth", for comparing.
func describePoint(point eval.Point) string {
	return fmt.Sprintf("%s %d %s %d", point.Kind, point.Line, point.Name, point.Depth())
}

func TestTraceRecordsEveryPoint(t *testing.T) {
	trace := traceOf(t, tracedProgram)
	expected := []string{
		"started 2  0",
		"bound 2 apple_count 0",
		"entered 4 cells_for 1",
		"bound 5 total 1",
		"returned 6 cells_for 1",
		"bound 9 apple_cells 0",
		"bound 10 doubled 0",
		"finished 10  0",
	}
	if len(trace.Points) != len(expected) {
		t.Fatalf("expected %d points, got %d", len(expected), len(trace.Points))
	}
	for index, point := range trace.Points {
		if found := describePoint(point); found != expected[index] {
			t.Errorf("point %d is %q, expected %q", index, found, expected[index])
		}
	}
}

func TestTraceSnapshotsEachFrame(t *testing.T) {
	trace := traceOf(t, tracedProgram)
	started := trace.Points[0]
	if len(started.Frames[0].Values) != 1 || started.Frames[0].Values[0].Name != "cells_per_word" ||
		!started.Frames[0].Values[0].IsConst {
		t.Errorf("at the start only the constant should be known, got %+v", started.Frames[0].Values)
	}
	inside := trace.Points[3] // total has just been bound, inside cells_for
	if len(inside.Frames) != 2 || inside.Frames[1].Function != "cells_for" || inside.Frames[1].CallLine != 9 {
		t.Fatalf("inside the call there should be two frames, the second cells_for from line 9: %+v", inside.Frames)
	}
	var names []string
	for _, shown := range inside.Frames[1].Values {
		names = append(names, shown.Name+"="+shown.Text)
	}
	if strings.Join(names, " ") != "word_count=3 total=12" {
		t.Errorf("cells_for's frame should hold its parameter and its let, got %v", names)
	}
	if returned := trace.Points[4]; returned.Result == nil || returned.Result.Text != "12" {
		t.Errorf("the return point should hold the value returned, got %+v", returned.Result)
	}
	if len(trace.Points[2].Frames[0].Values) != 2 {
		t.Errorf("a snapshot should not change as the run goes on")
	}
}

func TestMovingThroughATrace(t *testing.T) {
	trace := traceOf(t, tracedProgram)
	// 0 started, 1 apple_count, 2 entered, 3 total, 4 returned, 5 apple_cells, 6 doubled, 7 finished
	moves := []struct {
		name     string
		move     func(int) int
		from, to int
	}{
		{"into a call", trace.Into, 1, 2},
		{"over a call", trace.Over, 1, 5},
		{"over, inside a call", trace.Over, 2, 3},
		{"over, from a return", trace.Over, 4, 5},
		{"out of a call", trace.Out, 3, 5},
		{"out, at the top, to the end", trace.Out, 5, 7},
		{"back over a call", trace.BackOver, 5, 1},
		{"back into a call", trace.BackInto, 5, 4},
		{"past the end stays", trace.Into, 7, 7},
		{"before the start stays", trace.BackInto, 0, 0},
	}
	for _, move := range moves {
		if found := move.move(move.from); found != move.to {
			t.Errorf("%s: from %d went to %d, expected %d", move.name, move.from, found, move.to)
		}
	}
	breakpoints := map[int]bool{5: true, 10: true}
	if found := trace.Continue(0, breakpoints); found != 3 {
		t.Errorf("continue should stop at the breakpoint on line 5, inside the call; got point %d", found)
	}
	if found := trace.Continue(3, breakpoints); found != 6 {
		t.Errorf("continue again should stop on line 10; got point %d", found)
	}
	if found := trace.Continue(6, breakpoints); found != 7 {
		t.Errorf("with no breakpoint left, continue should go to the end; got point %d", found)
	}
	if found := trace.BackContinue(6, breakpoints); found != 3 {
		t.Errorf("continuing back should stop on line 5; got point %d", found)
	}
}

func TestTraceStopsWhereTheRunFails(t *testing.T) {
	trace := traceOf(t, "fn share_of(part: Int, whole: Int) -> Ratio {\n   let share: Ratio = Ratio(part, whole)\n   return share\n}\n"+
		"let apple_count: Int = 0\nlet broken: Ratio = share_of(1, apple_count)\nlet after: Int = 1\n")
	last := trace.Points[len(trace.Points)-1]
	if last.Kind != eval.Stopped || last.Line != 2 || last.Problem == nil || !strings.Contains(last.Problem.Message, "can't be 0") {
		t.Fatalf("the trace should end where the run stopped, on line 2: %s %v", describePoint(last), last.Problem)
	}
	if len(last.Frames) != 2 || last.Frames[1].Function != "share_of" {
		t.Errorf("the failing call's frame should still be there, to show where it failed: %+v", last.Frames)
	}
}

func TestTracingMatchesRunning(t *testing.T) {
	program, _ := Source(tracedProgram)
	bindings, _ := program.Run()
	finished := program.Trace().Points
	top := finished[len(finished)-1].Frames[0].Values
	if len(top) != len(bindings) {
		t.Fatalf("a traced run should give the same values as a plain one: %d and %d", len(top), len(bindings))
	}
	for index, binding := range bindings {
		if top[index].Name != binding.Declaration.Name.Text || top[index].Text != binding.Value.Show() {
			t.Errorf("value %d: traced %s=%s, ran %s=%s", index, top[index].Name, top[index].Text,
				binding.Declaration.Name.Text, binding.Value.Show())
		}
	}
}
