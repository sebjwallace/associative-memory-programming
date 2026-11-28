package amt

import (
	"fmt"
	"strings"
	"testing"
)

const debuggedProgram = `const cells_per_word: Int = 4
let fruit: Volume = Volume(size: 16, density: 25%)
let apple: CellSet[fruit] = fruit{1, 2, 3}

fn shared_by(fruit: Volume, first: CellSet[fruit], second: CellSet[fruit]) -> CellSet[fruit] {
   let both: CellSet[fruit] = first & second
   return both
}

let cherry: CellSet[fruit] = fruit{2, 4}
let red: CellSet[fruit] = shared_by(fruit, apple, cherry)
let red_count: Int = red.size
`

func debugEditor(t *testing.T) *Editor {
	t.Helper()
	editor := openEditor(t, debuggedProgram)
	editor.Update(windowSize(120, 36))
	press(editor, ":debug", "<enter>")
	if editor.mode != debugMode || editor.debug == nil {
		t.Fatalf(":debug should start debugging, got mode %v", editor.mode)
	}
	return editor
}

func expectInView(t *testing.T, editor *Editor, expected ...string) {
	t.Helper()
	view := editor.View()
	for _, text := range expected {
		if !strings.Contains(view, text) {
			t.Errorf("the view should show %q:\n%s", text, view)
		}
	}
}

func TestDebuggingStartsBeforeTheFirstLine(t *testing.T) {
	editor := debugEditor(t)
	expectInView(t, editor, "DEBUG", "step 1 of", "ready: 1 constant known before running", " 2▶ let fruit",
		"const cells_per_word: Int = 4", "n next")
}

func TestSteppingShowsEachValueAndDrawsCellSets(t *testing.T) {
	editor := debugEditor(t)
	press(editor, "n")
	expectInView(t, editor, " 2▶", "line 2: fruit = Volume(size: 16, density: 25%)", "16 cells, density 25%: at most 4 active at once")
	press(editor, "n")
	expectInView(t, editor, " 3▶", "line 3: apple = fruit{1, 2, 3}", "3 of 16 cells of fruit")
}

func TestSteppingIntoAndOutOfAFunction(t *testing.T) {
	editor := debugEditor(t)
	press(editor, "nnn") // fruit, apple, cherry
	expectInView(t, editor, "line 10: cherry = fruit{2, 4}")
	press(editor, "s")
	expectInView(t, editor, " 5▶", "called shared_by from line 11, with fruit = Volume(size: 16, density: 25%), first = fruit{1, 2, 3}",
		"shared_by (called on line 11)")
	press(editor, "s")
	expectInView(t, editor, " 6▶", "line 6: both = fruit{2}", "1 of 16 cells of fruit")
	press(editor, "s")
	expectInView(t, editor, " 7▶", "line 7: shared_by returns fruit{2}", "returns CellSet[fruit] = fruit{2}")
	press(editor, "s")
	expectInView(t, editor, "11▶", "line 11: red = fruit{2}")
	if strings.Contains(editor.View(), "called on line") {
		t.Errorf("after returning, the call's frame should be gone:\n%s", editor.View())
	}
}

func TestSteppingOverAndBack(t *testing.T) {
	editor := debugEditor(t)
	press(editor, "nnnn") // fruit, apple, cherry, red (over the call)
	expectInView(t, editor, "line 11: red = fruit{2}")
	press(editor, "N")
	expectInView(t, editor, "line 10: cherry = fruit{2, 4}")
	press(editor, "s", "f")
	expectInView(t, editor, "line 11: red = fruit{2}")
	press(editor, "S")
	expectInView(t, editor, "line 7: shared_by returns fruit{2}")
	press(editor, "G")
	expectInView(t, editor, "finished: every line has run")
	press(editor, "g")
	expectInView(t, editor, "ready:")
}

func TestBreakpoints(t *testing.T) {
	editor := openEditor(t, debuggedProgram)
	editor.Update(windowSize(120, 36))
	press(editor, "jjjjj", "b") // line 6, inside shared_by
	if !editor.breakpoints[6] || !strings.Contains(editor.message, "breakpoint on line 6") {
		t.Fatalf("b should set a breakpoint on the cursor's line, got %v, %q", editor.breakpoints, editor.message)
	}
	expectInView(t, editor, " 6● ")
	press(editor, ":debug", "<enter>", "c")
	expectInView(t, editor, "line 6: both = fruit{2}")
	press(editor, "c")
	expectInView(t, editor, "finished")
	press(editor, "C")
	expectInView(t, editor, "line 6: both = fruit{2}")
	press(editor, "b")
	if editor.breakpoints[6] {
		t.Errorf("b while debugging should clear the breakpoint on the current line")
	}
}

func TestBreakpointsMoveWithTheirLines(t *testing.T) {
	editor := openEditor(t, "let apple_count: Int = 1\nlet cherry_count: Int = 2\nlet lemon_count: Int = 3\n")
	press(editor, "jj", "b")                                     // on lemon_count, line 3
	press(editor, "kk", "o", "let plum_count: Int = 4", "<esc>") // a line added above it
	if !editor.breakpoints[4] || editor.breakpoints[3] {
		t.Errorf("the breakpoint should follow lemon_count down to line 4, got %v", editor.breakpoints)
	}
	press(editor, "k", "dd") // a line taken away above it
	if !editor.breakpoints[3] {
		t.Errorf("the breakpoint should follow lemon_count back up to line 3, got %v", editor.breakpoints)
	}
	press(editor, "jj", "dd") // its own line taken away
	if len(editor.breakpoints) != 0 {
		t.Errorf("deleting the line should remove its breakpoint, got %v", editor.breakpoints)
	}
}

func TestSelectingValuesInTheSidePanel(t *testing.T) {
	editor := debugEditor(t)
	press(editor, "nn") // apple is current, and selected
	press(editor, "k")  // fruit
	expectInView(t, editor, "16 cells, density 25%")
	press(editor, "k", "k") // past the constant and the heading: stays on the first value
	if entries := editor.panelEntries(); entries[editor.debug.selected].heading {
		t.Errorf("headings can't be selected")
	}
}

func TestDebuggingAFailingRunStopsWhereItFailed(t *testing.T) {
	editor := openEditor(t, "let fruit: Volume = Volume(size: 16, density: 25%)\nlet place: Int = 10 + 10\nlet far: CellSet[fruit] = fruit{place}\n")
	editor.Update(windowSize(120, 30))
	press(editor, ":debug", "<enter>", "G")
	expectInView(t, editor, "stopped: line 3, col 33: index 20 is outside fruit (1..16)", "3▶ let far")
}

func TestDebuggingNeedsAProgramWithoutProblems(t *testing.T) {
	editor := openEditor(t, "let apple_count: Int = 2%\n")
	press(editor, ":debug", "<enter>")
	if editor.mode == debugMode {
		t.Fatalf("a program with problems can't be debugged")
	}
	expectInView(t, editor, "can't debug yet: 1 problem to fix first")
}

func TestStoppingDebugging(t *testing.T) {
	editor := debugEditor(t)
	press(editor, "nn", "q")
	if editor.mode != normalMode || editor.debug != nil {
		t.Fatalf("q should stop debugging")
	}
	if editor.line != 2 {
		t.Errorf("the cursor should be left on the line debugging was at, got line %d", editor.line+1)
	}
	if strings.Contains(editor.View(), "▶") {
		t.Errorf("the debug mark should be gone")
	}
}

func TestCommandsFromDebugModeReturnToIt(t *testing.T) {
	editor := debugEditor(t)
	press(editor, ":w", "<enter>")
	if editor.mode != debugMode {
		t.Errorf("a command typed while debugging should return to debugging, got %v", editor.mode)
	}
	press(editor, ":close", "<enter>")
	if editor.mode != normalMode || editor.debug != nil {
		t.Errorf(":close should stop debugging")
	}
}

func TestTheDebuggedLineIsKeptAwayFromTheEdge(t *testing.T) {
	var text strings.Builder
	for index := 1; index <= 60; index++ {
		fmt.Fprintf(&text, "let apple_%d: Int = 1\n", index)
	}
	editor := openEditor(t, text.String())
	editor.Update(windowSize(120, 30))
	press(editor, ":debug", "<enter>")
	for step := 0; step < 40; step++ {
		press(editor, "n")
		rows := editor.textRows()
		if editor.line < editor.topLine || editor.line >= editor.topLine+rows-2 {
			t.Fatalf("step %d: line %d is too near the edge of the text shown (lines %d to %d)", step, editor.line+1,
				editor.topLine+1, editor.topLine+rows)
		}
	}
}

