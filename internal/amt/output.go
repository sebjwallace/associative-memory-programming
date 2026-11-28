package amt

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// runOutput is what :run shows below the text: the value given to every name,
// or the problems that stopped the program from running.
type runOutput struct {
	title string
	lines []outputLine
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
)

// run runs the text as it stands, saved or not.
func (editor *Editor) run() {
	if len(editor.problems) > 0 {
		output := &runOutput{title: "can't run yet: " + countOf(len(editor.problems), "problem") + " to fix first"}
		for _, problem := range editor.problems {
			output.lines = append(output.lines, outputLine{text: problem.Describe(), problem: true})
		}
		editor.output = output
		return
	}
	if len(editor.program.Declarations) == 0 {
		editor.output = &runOutput{title: "nothing to run yet", lines: []outputLine{
			{text: "declare a value, such as:  let apple_count: Int = 3"},
		}}
		return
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
	editor.output = output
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
	title := " " + editor.output.title + " "
	rule := outputRuleStyle.Render("──") + outputTitleStyle.Render(title) +
		outputRuleStyle.Render(strings.Repeat("─", max(0, editor.width-2-lipgloss.Width(title)-10))) +
		hintKeyStyle.Render(" :close") + outputRuleStyle.Render(" ─")
	shown := []string{truncate(rule, editor.width)}

	lines := editor.output.lines
	room := rows - 1
	hidden := 0
	if len(lines) > room {
		hidden = len(lines) - room + 1
		lines = lines[:room-1]
	}
	for _, line := range lines {
		style := outputValueStyle
		if line.problem {
			style = outputProblemStyle
		}
		shown = append(shown, truncate(" "+style.Render(line.text), editor.width))
	}
	if hidden > 0 {
		shown = append(shown, hintStyle.Render(fmt.Sprintf(" … and %d more", hidden)))
	}
	return shown
}

func countOf(count int, thing string) string {
	if count == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", count, thing)
}
