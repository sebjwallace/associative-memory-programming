package amt

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
)

// reservedRows are the rows below the text: the status line, the message or
// command line, and the key hints.
const reservedRows = 3

// Colours are terminal colour numbers 0 to 15, so AMT follows the terminal's
// own theme and works on the plainest terminals.
var (
	keywordStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Bold(true)
	typeNameStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	nameStyle        = lipgloss.NewStyle()
	literalStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	textStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	commentStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Italic(true)
	punctuationStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	invalidStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	errorMark        = lipgloss.NewStyle().Underline(true).Foreground(lipgloss.Color("1"))
	gutterStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	cursorStyle      = lipgloss.NewStyle().Reverse(true)

	statusStyle = lipgloss.NewStyle().Reverse(true)
	modeStyles  = map[mode]lipgloss.Style{
		normalMode:  lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("4")).Foreground(lipgloss.Color("15")),
		insertMode:  lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("2")).Foreground(lipgloss.Color("0")),
		commandMode: lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("3")).Foreground(lipgloss.Color("0")),
		searchMode:  lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("3")).Foreground(lipgloss.Color("0")),
		debugMode:   lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("1")).Foreground(lipgloss.Color("15")),
		outputMode:  lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("5")).Foreground(lipgloss.Color("15")),
	}
	problemStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	hintKeyStyle = lipgloss.NewStyle().Bold(true)
	hintStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

func styleFor(kind syntax.Kind) lipgloss.Style {
	switch {
	case kind == syntax.Keyword:
		return keywordStyle
	case kind == syntax.TypeName:
		return typeNameStyle
	case kind == syntax.IntLit || kind == syntax.RatioLit || kind == syntax.BoolLit:
		return literalStyle
	case kind == syntax.TextLit:
		return textStyle
	case kind == syntax.Comment:
		return commentStyle
	case kind == syntax.Invalid:
		return invalidStyle
	case kind.IsPunctuation():
		return punctuationStyle
	}
	return nameStyle
}

// cellLook is how one character of the text is drawn.
type cellLook struct {
	kind    syntax.Kind
	problem bool
}

// lineLooks gives a look for every character on every line, from the tokens
// and errors the lexer produced for the whole buffer.
func (editor *Editor) lineLooks() [][]cellLook {
	looks := make([][]cellLook, len(editor.contents.lines))
	for index, line := range editor.contents.lines {
		looks[index] = make([]cellLook, len(line))
		for col := range looks[index] {
			looks[index][col].kind = syntax.Name
		}
	}
	paint := func(start, end syntax.Pos, apply func(*cellLook)) {
		for line := start.Line; line <= end.Line && line-1 < len(looks); line++ {
			row := looks[line-1]
			from, to := 0, len(row)
			if line == start.Line {
				from = start.Col - 1
			}
			if line == end.Line {
				to = min(to, end.Col-1)
			}
			for col := max(0, from); col < to; col++ {
				apply(&row[col])
			}
		}
	}
	for _, token := range editor.tokens {
		kind := token.Kind
		paint(token.Start, token.End, func(look *cellLook) { look.kind = kind })
	}
	for _, problem := range editor.problems {
		paint(problem.Start, problem.End, func(look *cellLook) { look.problem = true })
	}
	return looks
}

// gutterWidth is the width of the line numbers, the mark beside them (the
// line being debugged, or a breakpoint) and a space.
func (editor *Editor) gutterWidth() int {
	return len(fmt.Sprint(len(editor.contents.lines))) + 2
}

// textWidth is how wide the text is drawn: the whole screen, or what the side
// panel leaves while debugging.
func (editor *Editor) textWidth() int {
	if editor.debug == nil {
		return editor.width
	}
	return max(10, editor.width-editor.panelWidth()-1)
}

// gutter draws a line's number and its mark.
func (editor *Editor) gutter(line int) string {
	digits := editor.gutterWidth() - 2
	number := gutterStyle.Render(fmt.Sprintf("%*d", digits, line+1))
	debugging := editor.debug != nil && editor.point().Line == line+1
	breakpoint := editor.breakpoints[line+1]
	switch {
	case debugging && breakpoint:
		return debugLineStyle.Render(fmt.Sprintf("%*d", digits, line+1)) + breakpointStyle.Render("▶") + " "
	case debugging:
		return debugLineStyle.Render(fmt.Sprintf("%*d▶", digits, line+1)) + " "
	case breakpoint:
		return number + breakpointStyle.Render("●") + " "
	}
	return number + "  "
}

// View draws the editor.
func (editor *Editor) View() string {
	if editor.width == 0 || editor.height == 0 {
		return ""
	}
	var rows []string
	looks := editor.lineLooks()
	gutter := editor.gutterWidth()
	width := editor.textWidth()
	columns := max(1, width-gutter)
	var panel []string
	if editor.debug != nil {
		panel = editor.panelLines(editor.textRows())
	}
	for screenRow := 0; screenRow < editor.textRows(); screenRow++ {
		line := editor.topLine + screenRow
		row := gutterStyle.Render(fmt.Sprintf("%*s ", gutter-1, "~"))
		if line < len(editor.contents.lines) {
			row = editor.gutter(line) + editor.renderLine(line, looks[line], columns)
		}
		if panel != nil {
			row = truncate(row, width)
			row += strings.Repeat(" ", max(0, width-lipgloss.Width(row))) + outputRuleStyle.Render("│") + panel[screenRow]
		}
		rows = append(rows, row)
	}
	rows = append(rows, editor.outputLines()...)
	rows = append(rows, editor.statusLine(), editor.messageLine(), editor.hintLine())
	return strings.Join(rows, "\n")
}

// renderLine draws the visible part of one line, grouping characters that
// look the same so each run is styled once.
func (editor *Editor) renderLine(line int, looks []cellLook, columns int) string {
	characters := editor.contents.lines[line]
	var builder strings.Builder
	var run []rune
	var runLook cellLook
	var runIsCursor bool
	flush := func() {
		if len(run) == 0 {
			return
		}
		style := styleFor(runLook.kind)
		if runLook.problem {
			style = style.Inherit(errorMark).Underline(true)
		}
		if runIsCursor {
			style = style.Inherit(cursorStyle).Reverse(true)
		}
		builder.WriteString(style.Render(string(run)))
		run = run[:0]
	}
	cursorHere := line == editor.line && editor.showsCursorInText()
	for col := editor.leftCol; col < len(characters) && col < editor.leftCol+columns; col++ {
		character := characters[col]
		if character == '\t' {
			character = ' '
		}
		isCursor := cursorHere && col == editor.col
		if isCursor != runIsCursor || looks[col] != runLook {
			flush()
			runLook, runIsCursor = looks[col], isCursor
		}
		run = append(run, character)
	}
	flush()
	if cursorHere && editor.col >= len(characters) {
		builder.WriteString(cursorStyle.Render(" "))
	}
	return builder.String()
}

func (editor *Editor) showsCursorInText() bool {
	return editor.mode == normalMode || editor.mode == insertMode
}

func (editor *Editor) statusLine() string {
	name := filepath.Base(editor.path)
	if editor.modified() {
		name += " [changed]"
	}
	left := modeStyles[editor.mode].Render(" "+editor.mode.String()+" ") + statusStyle.Render(" "+name+" ")
	problems := "no problems"
	switch count := len(editor.problems); count {
	case 0:
	case 1:
		problems = "1 problem"
	default:
		problems = fmt.Sprintf("%d problems", count)
	}
	right := fmt.Sprintf(" %s   line %d, col %d ", problems, editor.line+1, editor.col+1)
	if editor.mode == outputMode {
		right = fmt.Sprintf(" %s   output line %d of %d ", problems, editor.output.selected+1, len(editor.output.lines))
	}
	if editor.debug != nil {
		right = fmt.Sprintf(" step %d of %d   line %d ", editor.debug.at+1, len(editor.debug.trace.Points), editor.point().Line)
	}
	if editor.pendingKey != "" {
		right = " " + editor.pendingKey + "…" + right
	}
	gap := max(0, editor.width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + statusStyle.Render(strings.Repeat(" ", gap)+right)
}

// messageLine shows, in order of priority: the command or search being typed,
// a one-off message, or the problem under the cursor or nearest after it.
func (editor *Editor) messageLine() string {
	switch editor.mode {
	case commandMode:
		return ":" + string(editor.input) + cursorStyle.Render(" ")
	case searchMode:
		return "/" + string(editor.input) + cursorStyle.Render(" ")
	}
	if editor.message != "" {
		return truncate(editor.message, editor.width)
	}
	if editor.debug != nil {
		return truncate(editor.debugMessage(), editor.width)
	}
	if problem, found := editor.problemToShow(); found {
		return truncate(problemStyle.Render(fmt.Sprintf("line %d, col %d: %s",
			problem.Start.Line, problem.Start.Col, problem.Message)), editor.width)
	}
	return ""
}

// problemToShow is the problem on the cursor's line if there is one,
// otherwise the first problem in the file.
func (editor *Editor) problemToShow() (source.Problem, bool) {
	for _, problem := range editor.problems {
		if problem.Start.Line-1 <= editor.line && editor.line <= problem.End.Line-1 {
			return problem, true
		}
	}
	if len(editor.problems) > 0 {
		return editor.problems[0], true
	}
	return source.Problem{}, false
}

var hints = map[mode][][2]string{
	normalMode: {{"i", "insert"}, {"a", "append"}, {"o", "new line"}, {"x", "delete"}, {"dd", "delete line"},
		{"u", "undo"}, {"/", "search"}, {"n", "next"}, {"b", "breakpoint"}, {":", "command"}, {"hjkl", "move"}},
	insertMode:  {{"esc", "normal mode"}, {"tab", "indent"}, {"", "type to write"}},
	commandMode: {{"run", "run"}, {"test", "run the tests"}, {"debug", "step through"}, {"close", "close output"}, {"w", "save"}, {"q", "quit"}, {"wq", "save and quit"}, {"q!", "quit without saving"}, {"esc", "cancel"}},
	searchMode:  {{"enter", "find"}, {"esc", "cancel"}, {"", "then n finds the next"}},
	outputMode:  {{"jk", "move"}, {"enter", "go to the line"}, {"g", "top"}, {"G", "bottom"}, {"z", "enlarge or shrink"}, {"[]", "layer"}, {"tab", "back to text"}, {":", "command"}},
	debugMode: {{"n", "next"}, {"s", "into"}, {"f", "out"}, {"N", "back"}, {"S", "back into"}, {"c", "to breakpoint"},
		{"C", "back to one"}, {"b", "breakpoint"}, {"jk", "values"}, {"z", "enlarge"}, {"[]", "layer"}, {"q", "stop"}},
}

func (editor *Editor) hintLine() string {
	var parts []string
	shown := hints[editor.mode]
	if editor.mode == normalMode && editor.output != nil {
		shown = append([][2]string{{"tab", "output"}}, shown...)
	}
	for _, hint := range shown {
		if hint[0] == "" {
			parts = append(parts, hintStyle.Render(hint[1]))
			continue
		}
		parts = append(parts, hintKeyStyle.Render(hint[0])+" "+hintStyle.Render(hint[1]))
	}
	return truncate(strings.Join(parts, "  "), editor.width)
}

func truncate(text string, width int) string {
	return lipgloss.NewStyle().MaxWidth(width).Render(text)
}
