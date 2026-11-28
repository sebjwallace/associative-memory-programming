package amt

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// runOutput is what :run shows below the text: the value given to every name,
// or the problems that stopped the program from running. In output mode one
// line is selected, and the pane scrolls to keep it in view.
type runOutput struct {
	title    string
	lines    []outputLine
	ranText  string // the text that was run, to tell when it has changed since
	selected int    // the selected line, counted from 0
	top      int    // the first line shown
}

type outputLine struct {
	text    string
	problem bool
	passed  bool        // a test that passed
	name    string      // the name given a value, for a line that shows one
	shown   value.Value // the value, so that a volume or cell set can be drawn
	line    int         // the line of the text it is about, counted from 1, for enter to go to; 0 for none
}

// drawable reports whether the line's value has a picture.
func (line outputLine) drawable() bool {
	_, drawable := pictured(line.name, line.shown, currentVersion(line.shown))
	return drawable
}

var (
	outputRuleStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	outputTitleStyle   = lipgloss.NewStyle().Bold(true)
	outputProblemStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	outputValueStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	outputPassedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	outputStaleStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Italic(true)
)

// run runs the text as it stands, saved or not.
func (editor *Editor) run() {
	if editor.debug != nil {
		editor.stopDebugging()
	}
	editor.output = editor.runText()
	editor.output.ranText = editor.contents.text()
}

func (editor *Editor) runText() *runOutput {
	if len(editor.problems) > 0 {
		output := &runOutput{title: "can't run yet: " + countOf(len(editor.problems), "problem") + " to fix first"}
		for _, problem := range editor.problems {
			output.lines = append(output.lines, outputLine{text: problem.Describe(), problem: true, line: problem.Start.Line})
		}
		return output
	}
	if len(editor.program.Declarations) == 0 {
		return &runOutput{title: "nothing to run yet", lines: []outputLine{
			{text: "declare a value, such as:  let apple_count: Int = 3"},
		}}
	}

	bindings, problem := editor.program.Run()
	output := &runOutput{title: "ran: " + countOf(len(bindings), "value")}
	width := 0
	var names []string
	for _, binding := range bindings {
		name := fmt.Sprintf("%s %s: %s%s", binding.Declaration.Keyword.Text, binding.Declaration.Name.Text, binding.Type,
			structureNote(currentVersion(binding.Value)))
		names = append(names, name)
		width = max(width, len(name))
	}
	for index, binding := range bindings {
		output.lines = append(output.lines, outputLine{
			text:  fmt.Sprintf("%-*s = %s", width, names[index], binding.Value.Show()),
			name:  binding.Declaration.Name.Text,
			shown: binding.Value,
			line:  binding.Declaration.Start().Line,
		})
	}
	if problem != nil {
		output.title = fmt.Sprintf("stopped at line %d, after %s", problem.Start.Line, countOf(len(bindings), "value"))
		output.lines = append(output.lines, outputLine{text: "stopped: " + problem.Describe(), problem: true, line: problem.Start.Line})
	}
	return output
}

// test runs the text as it stands with its tests, saved or not.
func (editor *Editor) test() {
	if editor.debug != nil {
		editor.stopDebugging()
	}
	editor.output = editor.testText()
	editor.output.ranText = editor.contents.text()
}

// testText runs the program's tests, each in its place, and lists how each
// went: a failed expect is shown as it is written, with what each side was.
func (editor *Editor) testText() *runOutput {
	if len(editor.problems) > 0 {
		output := editor.runText()
		output.title = "can't test yet: " + countOf(len(editor.problems), "problem") + " to fix first"
		return output
	}
	if len(editor.program.Tests) == 0 {
		return &runOutput{title: "no tests yet", lines: []outputLine{
			{text: `write one, such as:  test "apple is red" { expect ... }`},
		}}
	}
	text := editor.contents.text()
	_, problem, outcomes := editor.program.Test()
	passed := 0
	output := &runOutput{}
	for _, outcome := range outcomes {
		test := outcome.Test
		if outcome.Passed() {
			passed++
			output.lines = append(output.lines, outputLine{text: "✓ " + test.Title(), passed: true, line: test.Start().Line})
			continue
		}
		output.lines = append(output.lines, outputLine{text: "✗ " + test.Title(), problem: true, line: test.Start().Line})
		for _, failure := range outcome.Failures {
			written := text[failure.Expect.Start().Offset:failure.Expect.End().Offset]
			output.lines = append(output.lines, outputLine{
				text:    fmt.Sprintf("    line %d: %s, but %s", failure.Expect.Start().Line, written, failure.Detail),
				problem: true, line: failure.Expect.Start().Line,
			})
		}
		if outcome.Problem != nil {
			output.lines = append(output.lines, outputLine{text: "    stopped: " + outcome.Problem.Describe(), problem: true,
				line: outcome.Problem.Start.Line})
		}
		if outcome.NotRun != "" {
			output.lines = append(output.lines, outputLine{text: "    not run: " + outcome.NotRun, problem: true})
		}
	}
	output.title = fmt.Sprintf("tests: %d passed, %d failed", passed, len(outcomes)-passed)
	if passed == len(outcomes) {
		output.title = fmt.Sprintf("tests: all %s passed", countOf(len(outcomes), "test"))
	}
	if problem != nil {
		output.title += fmt.Sprintf("; the program stopped on line %d", problem.Start.Line)
	}
	return output
}

func (editor *Editor) outputKey(key tea.KeyMsg) tea.Cmd {
	output := editor.output
	switch key.String() {
	case "j", "down":
		output.selected++
	case "k", "up":
		output.selected--
	case "g", "home":
		output.selected = 0
	case "G", "end":
		output.selected = len(output.lines) - 1
	case "tab", "esc", "ctrl+c":
		editor.mode = normalMode
	case "z":
		editor.pictureLook = editor.pictureLook.other()
	case "[", "]":
		editor.changeLayer(key.String())
	case ":":
		editor.openLine(commandMode)
	case "enter":
		if line := output.lines[output.selected].line; line > 0 {
			editor.mode = normalMode
			editor.line, editor.col = line-1, 0
			return nil
		}
		editor.message = "this line isn't about a place in the text"
	}
	output.selected = max(0, min(output.selected, len(output.lines)-1))
	editor.scrollOutput()
	return nil
}

// scrollOutput keeps the selected line in view.
func (editor *Editor) scrollOutput() {
	output := editor.output
	room := editor.outputRows() - 1
	if output.selected < output.top {
		output.top = output.selected
	}
	if output.selected >= output.top+room {
		output.top = output.selected - room + 1
	}
	output.top = max(0, min(output.top, len(output.lines)-room))
}

// outputRows is how many rows the output pane takes: its lines and its title,
// up to half the screen. When there are volumes to draw it takes the half
// whatever is selected, so the pane doesn't jump as you move through it.
func (editor *Editor) outputRows() int {
	if editor.output == nil || editor.mode == debugMode || editor.debug != nil {
		return 0 // while debugging, the side panel shows the values instead
	}
	half := max(2, editor.height/2)
	for _, line := range editor.output.lines {
		if line.drawable() {
			return half
		}
	}
	return min(len(editor.output.lines)+1, half)
}

func (editor *Editor) outputLines() []string {
	rows := editor.outputRows()
	if rows == 0 {
		return nil
	}
	output := editor.output
	room := rows - 1

	title := outputTitleStyle.Render(" " + output.title + " ")
	if output.ranText != "" && output.ranText != editor.contents.text() {
		title += outputStaleStyle.Render("(the text has changed since: :run again) ")
	}
	if len(output.lines) > room {
		title += hintStyle.Render(fmt.Sprintf("lines %d–%d of %d ", output.top+1, min(output.top+room, len(output.lines)), len(output.lines)))
	}
	closing := hintKeyStyle.Render(" :close") + outputRuleStyle.Render(" ─")
	fill := max(0, editor.width-2-lipgloss.Width(title)-lipgloss.Width(closing))
	rule := outputRuleStyle.Render("──") + title + outputRuleStyle.Render(strings.Repeat("─", fill)) + closing
	shown := []string{truncate(rule, editor.width)}

	// In output mode, a selected volume or cell set is drawn beside the list.
	var drawing []string
	listWidth := editor.width
	if editor.mode == outputMode && output.lines[output.selected].drawable() {
		longest := 0
		for _, line := range output.lines {
			longest = max(longest, lipgloss.Width(line.text)+2)
		}
		listWidth = max(20, min(longest, editor.width/2))
		selected := output.lines[output.selected]
		drawn, _ := pictured(selected.name, selected.shown, currentVersion(selected.shown))
		drawing = picture(drawn, editor.width-listWidth-3, room, editor.pictureLook, editor.layer)
	}

	for row := 0; row < room; row++ {
		index := output.top + row
		text := ""
		if index < len(output.lines) {
			line := output.lines[index]
			style := outputValueStyle
			switch {
			case line.problem:
				style = outputProblemStyle
			case line.passed:
				style = outputPassedStyle
			}
			text = " " + line.text
			if editor.mode == outputMode && index == output.selected {
				style = style.Reverse(true)
			}
			text = truncate(text, listWidth)
			text = style.Render(text + strings.Repeat(" ", max(0, listWidth-lipgloss.Width(text))))
		}
		if drawing != nil {
			text = truncate(text, listWidth)
			text += strings.Repeat(" ", max(0, listWidth-lipgloss.Width(text))) + outputRuleStyle.Render(" │ ")
			if row < len(drawing) {
				text += drawing[row]
			}
		}
		shown = append(shown, truncate(text, editor.width))
	}
	return shown
}

func countOf(count int, thing string) string {
	if count == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", count, thing)
}

// currentVersion is the version of a volume's structure now, when a run has
// finished; other values have none.
func currentVersion(shown value.Value) int {
	if volume, isVolume := shown.(*value.Volume); isVolume {
		return volume.Version()
	}
	return 0
}

// structureNote says how much structure a volume held, beside its type.
func structureNote(version int) string {
	if version == 0 {
		return ""
	}
	return " (" + counted(version, "assembly", "assemblies") + ")"
}
