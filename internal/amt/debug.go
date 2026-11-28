package amt

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sebjwallace/associative-memory-programming/internal/eval"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// Debugging steps through a run, line by line, forwards and backwards. The
// whole run is recorded when debugging starts (eval.Trace); each move picks
// a point of that recording. A side panel shows the values in every call
// under way, and draws the selected one when it is a volume or a cell set.

type debugger struct {
	trace    *eval.Trace
	at       int // the point shown
	selected int // the selected entry in the side panel
	top      int // the first entry shown
}

// entry is one line of the side panel: a frame's heading, or a value.
type entry struct {
	heading bool
	text    string
	name    string
	shown   *eval.Shown // nil for a heading
	current bool        // the value this point is about
}

var (
	debugLineStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true)
	breakpointStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	panelHeadingStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	panelConstStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	panelCurrentStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
)

// startDebugging records a run of the text as it stands and stops at its start.
func (editor *Editor) startDebugging() {
	if len(editor.problems) > 0 {
		editor.output = editor.runText() // lists the problems that must be fixed first
		editor.output.title = "can't debug yet: " + countOf(len(editor.problems), "problem") + " to fix first"
		return
	}
	editor.debug = &debugger{trace: editor.program.Trace()}
	editor.mode = debugMode
	editor.moveTo(0)
}

func (editor *Editor) stopDebugging() {
	editor.debug = nil
	editor.mode = normalMode
}

func (editor *Editor) point() eval.Point { return editor.debug.trace.Points[editor.debug.at] }

// moveTo shows a point: the text follows its line, and the side panel
// selects the value it is about.
func (editor *Editor) moveTo(at int) {
	debug := editor.debug
	debug.at = at
	point := editor.point()
	editor.line, editor.col = point.Line-1, 0
	// Keep some of what comes next in view: when the line is near the edge
	// of the text, or off it, bring it a third of the way down.
	rows := editor.textRows()
	if margin := min(3, rows/4); editor.line < editor.topLine+margin || editor.line >= editor.topLine+rows-margin {
		editor.topLine = max(0, editor.line-rows/3)
	}
	debug.selected = 0
	for index, line := range editor.panelEntries() {
		if line.current {
			debug.selected = index
			break
		}
	}
	if !editor.panelEntries()[debug.selected].heading {
		return
	}
	for index, line := range editor.panelEntries() {
		if !line.heading {
			debug.selected = index
			break
		}
	}
}

func (editor *Editor) debugKey(key tea.KeyMsg) tea.Cmd {
	trace, at := editor.debug.trace, editor.debug.at
	entries := editor.panelEntries()
	switch key.String() {
	case "n":
		editor.moveTo(trace.Over(at))
	case "N":
		editor.moveTo(trace.BackOver(at))
	case "s":
		editor.moveTo(trace.Into(at))
	case "S":
		editor.moveTo(trace.BackInto(at))
	case "f":
		editor.moveTo(trace.Out(at))
	case "c":
		editor.moveTo(trace.Continue(at, editor.breakpoints))
	case "C":
		editor.moveTo(trace.BackContinue(at, editor.breakpoints))
	case "g":
		editor.moveTo(0)
	case "G":
		editor.moveTo(len(trace.Points) - 1)
	case "b":
		editor.toggleBreakpoint(editor.point().Line)
	case "j", "down":
		editor.debug.selected = nextValue(entries, editor.debug.selected, 1)
	case "k", "up":
		editor.debug.selected = nextValue(entries, editor.debug.selected, -1)
	case "z":
		editor.pictureLook = editor.pictureLook.other()
	case "[", "]":
		editor.changeLayer(key.String())
	case ":":
		editor.openLine(commandMode)
	case "q", "esc", "ctrl+c":
		editor.stopDebugging()
	}
	return nil
}

// nextValue moves the selection to the next value in a direction, passing
// over headings.
func nextValue(entries []entry, from, step int) int {
	for index := from + step; index >= 0 && index < len(entries); index += step {
		if !entries[index].heading {
			return index
		}
	}
	return from
}

// toggleBreakpoint sets or clears the breakpoint on a line, counted from 1.
func (editor *Editor) toggleBreakpoint(line int) {
	if editor.breakpoints[line] {
		delete(editor.breakpoints, line)
		editor.message = fmt.Sprintf("breakpoint on line %d cleared", line)
		return
	}
	editor.breakpoints[line] = true
	editor.message = fmt.Sprintf("breakpoint on line %d: while debugging, c runs on to it", line)
}

// linesInserted and linesRemoved keep breakpoints on the lines they were set
// on as lines are added and taken away above them. at counts from 1.
func (editor *Editor) linesInserted(at int) {
	editor.shiftBreakpoints(func(line int) (int, bool) {
		if line >= at {
			return line + 1, true
		}
		return line, true
	})
}

func (editor *Editor) linesRemoved(at int) {
	editor.shiftBreakpoints(func(line int) (int, bool) {
		switch {
		case line == at:
			return 0, false
		case line > at:
			return line - 1, true
		}
		return line, true
	})
}

func (editor *Editor) shiftBreakpoints(move func(int) (int, bool)) {
	moved := map[int]bool{}
	for line := range editor.breakpoints {
		if to, kept := move(line); kept {
			moved[to] = true
		}
	}
	editor.breakpoints = moved
}

// panelEntries lists the side panel: each call under way, innermost first,
// with its values. A function that has just returned shows what it returned.
func (editor *Editor) panelEntries() []entry {
	point := editor.point()
	var entries []entry
	for depth := len(point.Frames) - 1; depth >= 0; depth-- {
		frame := point.Frames[depth]
		innermost := depth == len(point.Frames)-1
		heading := filepath.Base(editor.path)
		switch {
		case frame.Function == "complete":
			heading = fmt.Sprintf("completing, on line %d", frame.CallLine)
		case frame.Function != "":
			heading = fmt.Sprintf("%s (called on line %d)", frame.Function, frame.CallLine)
		}
		entries = append(entries, entry{heading: true, text: heading})
		if innermost && point.Result != nil {
			result := *point.Result
			label := "returns "
			if point.Kind == eval.Answered {
				label = "answer: "
			}
			entries = append(entries, entry{text: label + result.Type + " = " + result.Text, name: point.Name,
				shown: &result, current: true})
		}
		for index := range frame.Values {
			shown := frame.Values[index]
			text := shown.Name + ": " + shown.Type + structureNote(shown.Version) + " = " + shown.Text
			if shown.IsConst {
				text = "const " + text
			}
			current := innermost && shown.Name == point.Name && (point.Kind == eval.Bound || point.Kind == eval.Contest)
			if point.Kind == eval.Asking && shown.Name == "cue" {
				current = innermost
			}
			if shown.Value.Type().Kind == value.StepKind {
				text = shown.Text // a step is shown as what happened in it
			}
			entries = append(entries, entry{text: text, name: shown.Name, shown: &shown, current: current})
		}
	}
	return entries
}

// panelWidth is how wide the side panel is while debugging.
func (editor *Editor) panelWidth() int {
	if editor.debug == nil {
		return 0
	}
	return max(30, editor.width*45/100)
}

// panelLines draws the side panel, rows lines high.
func (editor *Editor) panelLines(rows int) []string {
	width := editor.panelWidth()
	entries := editor.panelEntries()
	debug := editor.debug
	selected := entries[debug.selected]

	listRows := rows
	var drawing []string
	if selected.shown != nil {
		if drawn, drawable := pictured(selected.name, selected.shown.Value, selected.shown.Version); drawable {
			listRows = max(3, min(len(entries), rows/3))
			drawing = picture(drawn, width-1, rows-listRows-1, editor.pictureLook, editor.layer)
		}
	}

	if debug.selected < debug.top {
		debug.top = debug.selected
	}
	if debug.selected >= debug.top+listRows {
		debug.top = debug.selected - listRows + 1
	}
	var lines []string
	for index := debug.top; index < len(entries) && len(lines) < listRows; index++ {
		line := entries[index]
		text := truncate(" "+line.text, width-1)
		style := lipgloss.NewStyle()
		switch {
		case line.heading:
			style = panelHeadingStyle
		case line.current:
			style = panelCurrentStyle
		case line.shown != nil && line.shown.IsConst:
			style = panelConstStyle
		}
		if index == debug.selected {
			style = style.Reverse(true)
			text += strings.Repeat(" ", max(0, width-1-lipgloss.Width(text)))
		}
		lines = append(lines, style.Render(text))
	}
	if drawing != nil {
		for len(lines) < listRows {
			lines = append(lines, "")
		}
		lines = append(lines, outputRuleStyle.Render(strings.Repeat("─", width-1)))
		for _, line := range drawing {
			lines = append(lines, " "+line)
		}
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	return lines[:rows]
}

// debugMessage says what happened at the point shown.
func (editor *Editor) debugMessage() string {
	point := editor.point()
	switch point.Kind {
	case eval.Started:
		constants := len(point.Frames[0].Values)
		return fmt.Sprintf("ready: %s known before running. n runs the next line, s steps into calls",
			countOf(constants, "constant"))
	case eval.Bound:
		for _, shown := range point.Frames[len(point.Frames)-1].Values {
			if shown.Name == point.Name {
				return fmt.Sprintf("line %d: %s = %s", point.Line, shown.Name, shown.Text)
			}
		}
	case eval.Entered:
		frame := point.Frames[len(point.Frames)-1]
		var given []string
		for _, shown := range frame.Values {
			given = append(given, shown.Name+" = "+shown.Text)
		}
		return fmt.Sprintf("line %d: called %s from line %d, with %s", point.Line, point.Name, frame.CallLine,
			strings.Join(given, ", "))
	case eval.Returned:
		return fmt.Sprintf("line %d: %s returns %s", point.Line, point.Name, point.Result.Text)
	case eval.Stopped:
		return problemStyle.Render("stopped: " + point.Problem.Describe())
	case eval.Asking:
		frame := point.Frames[len(point.Frames)-1]
		return fmt.Sprintf("line %d: completing the cue %s: s steps through each contest, n goes on to the answer",
			point.Line, frame.Values[0].Text)
	case eval.Contest:
		step := point.Frames[len(point.Frames)-1].Values[0].Value.(value.Step)
		return fmt.Sprintf("line %d, step %d of %d: %s", point.Line, step.Number, step.Of, step.Show())
	case eval.Answered:
		return fmt.Sprintf("line %d: the completion answers: %s", point.Line, point.Result.Text)
	case eval.Finished:
		return fmt.Sprintf("finished: every line has run (%s). N steps back, g goes to the start",
			countOf(len(point.Frames[0].Values), "value"))
	}
	return ""
}

// drawnSpace is the space of the value drawn now, if a space is drawn.
func (editor *Editor) drawnSpace() *value.Space {
	var shown value.Value
	switch {
	case editor.debug != nil:
		if selected := editor.panelEntries()[editor.debug.selected]; selected.shown != nil {
			shown = selected.shown.Value
		}
	case editor.output != nil:
		shown = editor.output.lines[editor.output.selected].shown
	}
	space, _ := shown.(*value.Space)
	if cells, isCells := shown.(value.CellSet); isCells {
		space, _ = cells.Holder().(*value.Space)
	}
	return space
}

// changeLayer moves the layer drawn of a three-dimensional space: [ to the one
// before, ] to the one after.
func (editor *Editor) changeLayer(key string) {
	space := editor.drawnSpace()
	if space == nil || len(space.Shape) != 3 {
		editor.message = "[ and ] move through the layers of a space with three dimensions"
		return
	}
	if key == "[" {
		editor.layer--
	} else {
		editor.layer++
	}
	editor.layer = max(1, min(editor.layer, space.Shape[2]))
}
