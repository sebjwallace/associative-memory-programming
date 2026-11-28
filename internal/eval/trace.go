package eval

import (
	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// A trace records a run, point by point, so that a debugger can move through
// it in either direction. AMP is deterministic and its values never change,
// so a recording of a run is exactly the run: stepping back through it shows
// what really happened, not a reconstruction.

// PointKind says what happened at a point in a run.
type PointKind int

const (
	Started  PointKind = iota // before the first line runs; constants are already known
	Bound                     // a name was given its value
	Entered                   // a function was called, and given its values
	Returned                  // a function returned its value
	Stopped                   // the run stopped with a problem
	Finished                  // the run reached the end
	Asking                    // a completion began, with its cue
	Contest                   // a step of a completion: a contest, and what it settled
	Answered                  // a completion finished, with its result
)

func (kind PointKind) String() string {
	return [...]string{"started", "bound", "entered", "returned", "stopped", "finished", "asking", "contest", "answered"}[kind]
}

// Shown is a name and its value as it was at one point of a run. The text is
// kept as it was then, since a volume's name can change later (a volume made
// in a function takes its caller's name when returned).
type Shown struct {
	Name    string
	Type    string
	Text    string
	IsConst bool
	Value   value.Value
	// For a volume: the version of its structure at this point, so that it is
	// shown as it was then, not as it became later.
	Version int
}

// Frame is one function's values at a point: the top of the file, or a call.
type Frame struct {
	Function string // empty for the top of the file
	CallLine int    // the line the function was called from
	Values   []Shown
}

// Point is one moment of a run.
type Point struct {
	Kind    PointKind
	Line    int    // the line the point is about
	Name    string // the name just bound, or the function entered or returned from
	Result  *Shown // what a function returned
	Problem *source.Problem
	Frames  []Frame // the calls under way, the top of the file first
}

// Depth is how many calls deep the point is: 0 at the top of the file.
func (point Point) Depth() int { return len(point.Frames) - 1 }

// Trace is the recording of a run.
type Trace struct {
	Points []Point
	live   []*liveFrame
}

type liveFrame struct {
	function string
	callLine int
	values   []Shown
}

func show(name string, shown value.Value, isConst bool) Shown {
	snapshot := Shown{Name: name, Type: shown.Type().String(), Text: shown.Show(), IsConst: isConst, Value: shown}
	if volume, isVolume := shown.(*value.Volume); isVolume {
		snapshot.Version = volume.Version()
	}
	return snapshot
}

func (trace *Trace) push(function string, callLine int) {
	trace.live = append(trace.live, &liveFrame{function: function, callLine: callLine})
}

func (trace *Trace) pop() { trace.live = trace.live[:len(trace.live)-1] }

func (trace *Trace) bind(name string, bound value.Value, isConst bool) {
	frame := trace.live[len(trace.live)-1]
	frame.values = append(frame.values, show(name, bound, isConst))
}

// record adds a point, with a snapshot of every frame as it is now. A volume's
// structure grows as the run goes on, so its version is taken afresh.
func (trace *Trace) record(point Point) {
	for _, frame := range trace.live {
		values := append([]Shown(nil), frame.values...)
		for index := range values {
			if volume, isVolume := values[index].Value.(*value.Volume); isVolume {
				values[index].Version = volume.Version()
			}
		}
		point.Frames = append(point.Frames, Frame{Function: frame.function, CallLine: frame.callLine, Values: values})
	}
	trace.Points = append(trace.Points, point)
}

// RunTraced runs like Run, and records every point of the run as it goes.
func RunTraced(declarations []Binding, functions Functions) (*Trace, []Binding, *source.Problem) {
	trace := &Trace{}
	trace.push("", 0)
	firstLine := 1
	for _, binding := range declarations {
		if binding.Declaration.IsConst() {
			trace.bind(binding.Declaration.Name.Text, binding.Value, true)
		} else if firstLine == 1 {
			firstLine = binding.Declaration.Start().Line
		}
	}
	trace.record(Point{Kind: Started, Line: firstLine})
	bindings, problem := run(declarations, functions, trace)
	if problem != nil {
		trace.record(Point{Kind: Stopped, Line: problem.Start.Line, Problem: problem})
	} else {
		last := firstLine
		if len(declarations) > 0 {
			last = declarations[len(declarations)-1].Declaration.Start().Line
		}
		trace.record(Point{Kind: Finished, Line: last})
	}
	return trace, bindings, problem
}

// The hooks the evaluator calls. With no trace they do nothing, so a plain
// run costs nothing extra.

func (trace *Trace) bound(declaration *syntax.Declaration, bound value.Value) {
	if trace == nil {
		return
	}
	trace.bind(declaration.Name.Text, bound, false)
	trace.record(Point{Kind: Bound, Line: declaration.Start().Line, Name: declaration.Name.Text})
}

func (trace *Trace) entered(function *syntax.Function, callLine int, arguments []value.Value) {
	if trace == nil {
		return
	}
	trace.push(function.Name.Text, callLine)
	for index, parameter := range function.Parameters {
		trace.bind(parameter.Name.Text, arguments[index], false)
	}
	trace.record(Point{Kind: Entered, Line: function.Start().Line, Name: function.Name.Text})
}

func (trace *Trace) returned(function *syntax.Function, result value.Value) {
	if trace == nil {
		return
	}
	shown := show(function.Name.Text, result, false)
	trace.record(Point{Kind: Returned, Line: function.Return.Start.Line, Name: function.Name.Text, Result: &shown})
	trace.pop()
}

// Moving through a trace. Each takes the point the debugger is at and gives
// the point it moves to; where there is nowhere to go, it stays.

// Into moves to the very next point, into a call if one starts there.
func (trace *Trace) Into(at int) int { return min(at+1, len(trace.Points)-1) }

// BackInto moves to the point just before, into a call if one ended there.
func (trace *Trace) BackInto(at int) int { return max(at-1, 0) }

// Over moves to the next point no deeper than this one, passing over calls.
func (trace *Trace) Over(at int) int {
	return trace.forward(at, func(point Point) bool { return point.Depth() <= trace.Points[at].Depth() })
}

// BackOver moves to the point before no deeper than this one.
func (trace *Trace) BackOver(at int) int {
	return trace.backward(at, func(point Point) bool { return point.Depth() <= trace.Points[at].Depth() })
}

// Out moves to the first point after the current call has returned.
func (trace *Trace) Out(at int) int {
	if trace.Points[at].Depth() == 0 {
		return len(trace.Points) - 1
	}
	return trace.forward(at, func(point Point) bool { return point.Depth() < trace.Points[at].Depth() })
}

// Continue moves to the next point on one of the given lines (breakpoints),
// or to the end when there is none.
func (trace *Trace) Continue(at int, lines map[int]bool) int {
	return trace.forward(at, func(point Point) bool { return lines[point.Line] })
}

// BackContinue moves to the point before on one of the given lines, or to the
// start when there is none.
func (trace *Trace) BackContinue(at int, lines map[int]bool) int {
	return trace.backward(at, func(point Point) bool { return lines[point.Line] })
}

func (trace *Trace) forward(at int, stop func(Point) bool) int {
	for next := at + 1; next < len(trace.Points); next++ {
		if stop(trace.Points[next]) {
			return next
		}
	}
	return len(trace.Points) - 1
}

func (trace *Trace) backward(at int, stop func(Point) bool) int {
	for previous := at - 1; previous >= 0; previous-- {
		if stop(trace.Points[previous]) {
			return previous
		}
	}
	return 0
}

// completed records a completion step by step, as if it were a call: a point
// as it begins, with its cue; one for each step; and one with its answer.
// The steps are recorded from the result, which holds them in order: asking
// is deterministic and only reads, so this is exactly what happened.
func (trace *Trace) completed(result value.Result, line int) {
	if trace == nil || len(result.Steps) == 0 {
		return
	}
	trace.push("complete", line)
	frame := trace.live[len(trace.live)-1]
	frame.values = []Shown{show("cue", result.Cue, false)}
	trace.record(Point{Kind: Asking, Line: line, Name: "complete"})
	for _, step := range result.Steps {
		frame.values = []Shown{
			show("step", step, false),
			show("cue", result.Cue, false),
			show("found", step.Found, false),
			show("contested", step.Contested, false),
			show("still_open", step.Left, false),
		}
		trace.record(Point{Kind: Contest, Line: line, Name: "step"})
	}
	answer := show("complete", result, false)
	frame.values = []Shown{show("cue", result.Cue, false)}
	trace.record(Point{Kind: Answered, Line: line, Name: "complete", Result: &answer})
	trace.pop()
}
