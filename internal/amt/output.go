package amt

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
}

var (
	outputRuleStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	outputTitleStyle   = lipgloss.NewStyle().Bold(true)
	outputProblemStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	outputValueStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	outputStaleStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Italic(true)
)

// run runs the text as it stands, saved or not.
func (editor *Editor) run() {
	editor.output = editor.runText()
	editor.output.ranText = editor.contents.text()
}

func (editor *Editor) runText() *runOutput {
	if len(editor.problems) > 0 {
		output := &runOutput{title: "can't run yet: " + countOf(len(editor.problems), "problem") + " to fix first"}
		for _, problem := range editor.problems {
			output.lines = append(output.lines, outputLine{text: problem.Describe(), problem: true})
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
		name := fmt.Sprintf("%s %s: %s", binding.Declaration.Keyword.Text, binding.Declaration.Name.Text, binding.Type)
		names = append(names, name)
		width = max(width, len(name))
	}
	for index, binding := range bindings {
		output.lines = append(output.lines, outputLine{
			text: fmt.Sprintf("%-*s = %s", width, names[index], binding.Value.Show()),
		})
	}
	if problem != nil {
		output.title = fmt.Sprintf("stopped at line %d, after %s", problem.Start.Line, countOf(len(bindings), "value"))
		output.lines = append(output.lines, outputLine{text: "stopped: " + problem.Describe(), problem: true})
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
	case ":":
		editor.mode = commandMode
		editor.input = nil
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
// up to half the screen.
func (editor *Editor) outputRows() int {
	if editor.output == nil {
		return 0
	}
	return min(len(editor.output.lines)+1, max(2, editor.height/2))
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

	for index := output.top; index < len(output.lines) && index < output.top+room; index++ {
		line := output.lines[index]
		style := outputValueStyle
		if line.problem {
			style = outputProblemStyle
		}
		text := " " + line.text
		if editor.mode == outputMode && index == output.selected {
			style = style.Reverse(true)
			text = text + strings.Repeat(" ", max(0, editor.width-lipgloss.Width(text)))
		}
		shown = append(shown, truncate(style.Render(text), editor.width))
	}
	return shown
}

func countOf(count int, thing string) string {
	if count == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", count, thing)
}
