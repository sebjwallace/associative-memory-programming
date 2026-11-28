package amt

import "strings"

// buffer holds the text being edited as lines of characters. It always has at
// least one line. A cursor position is a line and a column, both counted from 0.
type buffer struct {
	lines [][]rune
}

func newBuffer(text string) buffer {
	text = strings.TrimSuffix(text, "\n")
	var lines [][]rune
	for _, line := range strings.Split(text, "\n") {
		lines = append(lines, []rune(line))
	}
	return buffer{lines: lines}
}

// text gives the buffer as a file's contents, ending with a newline.
func (contents buffer) text() string {
	var builder strings.Builder
	for _, line := range contents.lines {
		builder.WriteString(string(line))
		builder.WriteByte('\n')
	}
	return builder.String()
}

func (contents buffer) copy() buffer {
	lines := make([][]rune, len(contents.lines))
	for index, line := range contents.lines {
		lines[index] = append([]rune(nil), line...)
	}
	return buffer{lines: lines}
}

func (contents *buffer) insert(line, col int, character rune) {
	row := contents.lines[line]
	row = append(row[:col], append([]rune{character}, row[col:]...)...)
	contents.lines[line] = row
}

// split breaks a line in two at col, as pressing enter does. The new line
// starts with indent.
func (contents *buffer) split(line, col int, indent []rune) {
	row := contents.lines[line]
	before := append([]rune(nil), row[:col]...)
	after := append(append([]rune(nil), indent...), row[col:]...)
	contents.lines[line] = before
	contents.insertLine(line+1, after)
}

func (contents *buffer) insertLine(at int, row []rune) {
	contents.lines = append(contents.lines[:at], append([][]rune{row}, contents.lines[at:]...)...)
}

// deleteBefore removes the character before col, joining with the previous
// line when col is 0. It returns where the cursor goes.
func (contents *buffer) deleteBefore(line, col int) (int, int) {
	if col > 0 {
		row := contents.lines[line]
		contents.lines[line] = append(row[:col-1], row[col:]...)
		return line, col - 1
	}
	if line == 0 {
		return 0, 0
	}
	previous := contents.lines[line-1]
	joinedAt := len(previous)
	contents.lines[line-1] = append(previous, contents.lines[line]...)
	contents.lines = append(contents.lines[:line], contents.lines[line+1:]...)
	return line - 1, joinedAt
}

// deleteAt removes the character at col, if there is one.
func (contents *buffer) deleteAt(line, col int) bool {
	row := contents.lines[line]
	if col >= len(row) {
		return false
	}
	contents.lines[line] = append(row[:col], row[col+1:]...)
	return true
}

// deleteLine removes a whole line, leaving one empty line if it was the last.
func (contents *buffer) deleteLine(line int) {
	if len(contents.lines) == 1 {
		contents.lines[0] = nil
		return
	}
	contents.lines = append(contents.lines[:line], contents.lines[line+1:]...)
}

// leadingSpace is the indentation at the start of a line.
func (contents buffer) leadingSpace(line int) []rune {
	row := contents.lines[line]
	end := 0
	for end < len(row) && (row[end] == ' ' || row[end] == '\t') {
		end++
	}
	return append([]rune(nil), row[:end]...)
}

// find looks for term after the given position, wrapping around to the start.
func (contents buffer) find(term string, line, col int) (int, int, bool) {
	if term == "" {
		return line, col, false
	}
	needle := []rune(term)
	total := len(contents.lines)
	for step := 0; step < total; step++ {
		row := (line + step) % total
		from := 0
		if step == 0 {
			from = col + 1
		}
		if found := indexFrom(contents.lines[row], needle, from); found >= 0 {
			return row, found, true
		}
	}
	// Wrapped all the way round: the start of the cursor's own line is left.
	if found := indexFrom(contents.lines[line], needle, 0); found >= 0 && found <= col {
		return line, found, true
	}
	return line, col, false
}

func indexFrom(row, needle []rune, from int) int {
	for start := from; start+len(needle) <= len(row); start++ {
		if string(row[start:start+len(needle)]) == string(needle) {
			return start
		}
	}
	return -1
}
