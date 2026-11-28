// Package amt is Associative Memory Terminal: the environment people use to
// write, run and look into AMP programs.
//
// The editor is modal and small. Normal mode is for moving and acting; insert
// mode is for writing; the command line (:) and search (/) take a line of
// input. Esc always returns to normal mode, and the bar at the bottom always
// shows the keys that work where you are.
package amt

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebjwallace/associative-memory-programming/internal/check"
	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
)

type mode int

const (
	normalMode mode = iota
	insertMode
	commandMode
	searchMode
	outputMode // moving through the output pane
	debugMode  // stepping through a run
)

func (current mode) String() string {
	switch current {
	case insertMode:
		return "INSERT"
	case commandMode:
		return "COMMAND"
	case searchMode:
		return "SEARCH"
	case outputMode:
		return "OUTPUT"
	case debugMode:
		return "DEBUG"
	}
	return "NORMAL"
}

// indentText is what the tab key inserts: three spaces, as the specification's
// examples are indented.
const indentText = "   "

type snapshot struct {
	contents  buffer
	line, col int
}

// Editor is the Bubble Tea model for editing one AMP file.
type Editor struct {
	path      string
	contents  buffer
	savedText string

	line, col int // the cursor, counted from 0
	topLine   int // the first line shown
	leftCol   int // the first column shown
	width     int
	height    int

	mode        mode
	pendingKey  string // the first key of a two-key command, such as the d of dd
	input       []rune // what is being typed on the command or search line
	lastSearch  string
	message     string // a one-off message, shown until the next key
	undoHistory []snapshot
	insertStart *snapshot // the buffer as it was when insert mode began

	// What the interpreter's front end makes of the text, redone on every change.
	tokens   []syntax.Token
	problems []source.Problem
	program  *check.Program

	output *runOutput // what the last :run showed, until :close

	debug       *debugger    // the run being stepped through, while debugging
	breakpoints map[int]bool // lines, counted from 1, where c stops while debugging
	pictureLook look         // how volumes and cell sets are drawn: pixels or dots
	layer       int          // the layer of a three-dimensional volume drawn, from 1
	lineReturn  mode         // the mode to return to from the command or search line
}

// Open loads a file for editing. A file that does not exist yet starts empty
// and is created on the first save.
func Open(path string) (*Editor, error) {
	editor := &Editor{path: path, breakpoints: map[int]bool{}, layer: 1}
	data, readError := os.ReadFile(path)
	switch {
	case readError == nil:
		editor.contents = newBuffer(string(data))
		editor.savedText = editor.contents.text()
	case errors.Is(readError, fs.ErrNotExist):
		editor.contents = newBuffer("")
		editor.savedText = ""
		editor.message = fmt.Sprintf("%s is a new file: it will be created when you save with :w", filepath.Base(path))
	default:
		return nil, readError
	}
	editor.analyse()
	return editor, nil
}

func (editor *Editor) Init() tea.Cmd { return nil }

func (editor *Editor) modified() bool {
	return editor.contents.text() != editor.savedText
}

// analyse reads the text as the interpreter does: tokens for highlighting,
// and every problem the lexer, parser and checker find, shown as you type.
func (editor *Editor) analyse() {
	tokens, problems := syntax.Lex(editor.contents.text())
	file, parseProblems := syntax.Parse(tokens)
	program, checkProblems := check.Check(file)
	editor.tokens = tokens
	editor.problems = source.InOrder(append(append(problems, parseProblems...), checkProblems...))
	editor.program = program
}

// Update handles one message: a key, or a change in the terminal's size.
func (editor *Editor) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		editor.width, editor.height = message.Width, message.Height
	case tea.KeyMsg:
		editor.message = ""
		return editor, editor.key(message)
	}
	return editor, nil
}

// key handles one key message. Characters that arrive together (fast typing,
// or a burst over a slow line) come as one message, so outside insert mode
// each is handled in turn: "jji" moves down twice and then starts inserting.
// A paste in normal mode is put in as text, as one change.
func (editor *Editor) key(message tea.KeyMsg) tea.Cmd {
	if message.Type == tea.KeyRunes && message.Paste && editor.mode == normalMode {
		editor.startInsert()
		editor.typeText(message.Runes)
		editor.finishInsert()
		editor.col++
		editor.settleCursor()
		return nil
	}
	if message.Type == tea.KeyRunes && len(message.Runes) > 1 && editor.mode != insertMode {
		var command tea.Cmd
		for index, character := range message.Runes {
			if editor.mode == insertMode {
				// A key in the burst started insert mode: the rest is typed text.
				editor.typeText(message.Runes[index:])
				break
			}
			if next := editor.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{character}}); next != nil {
				command = next
			}
		}
		editor.settleCursor()
		return command
	}

	var command tea.Cmd
	switch editor.mode {
	case normalMode:
		command = editor.normalKey(message)
	case insertMode:
		editor.insertKey(message)
	case commandMode, searchMode:
		command = editor.lineKey(message)
	case outputMode:
		command = editor.outputKey(message)
	case debugMode:
		command = editor.debugKey(message)
	}
	editor.settleCursor()
	return command
}

func (editor *Editor) settleCursor() {
	editor.clampCursor()
	editor.scrollToCursor()
}

func (editor *Editor) normalKey(key tea.KeyMsg) tea.Cmd {
	pressed := key.String()
	if editor.pendingKey != "" {
		pending := editor.pendingKey
		editor.pendingKey = ""
		if pending == "d" && pressed == "d" {
			editor.remember()
			editor.contents.deleteLine(editor.line)
			editor.linesRemoved(editor.line + 1)
			editor.changed()
		}
		return nil
	}

	switch pressed {
	case "h", "left":
		editor.col--
	case "l", "right":
		editor.col++
	case "j", "down":
		editor.line++
	case "k", "up":
		editor.line--
	case "0", "home":
		editor.col = 0
	case "$", "end":
		editor.col = len(editor.currentLine())
	case "i":
		editor.startInsert()
	case "a":
		editor.startInsert()
		editor.col++
	case "o":
		editor.startInsert()
		indent := editor.contents.leadingSpace(editor.line)
		editor.contents.insertLine(editor.line+1, indent)
		editor.linesInserted(editor.line + 2)
		editor.line++
		editor.col = len(indent)
		editor.changed()
	case "x":
		editor.remember()
		if editor.contents.deleteAt(editor.line, editor.col) {
			editor.changed()
		} else {
			editor.forgetLast()
		}
	case "d":
		editor.pendingKey = "d"
	case "u":
		editor.undo()
	case "/":
		editor.openLine(searchMode)
	case "n":
		editor.search(editor.lastSearch)
	case ":":
		editor.openLine(commandMode)
	case "b":
		editor.toggleBreakpoint(editor.line + 1)
	case "tab":
		if editor.output == nil {
			editor.message = "there is no output to move to yet: :run makes some"
		} else {
			editor.mode = outputMode
		}
	case "ctrl+c":
		editor.message = "to quit, type :q (or :q! to quit without saving)"
	}
	return nil
}

func (editor *Editor) insertKey(key tea.KeyMsg) {
	switch key.Type {
	case tea.KeyEsc, tea.KeyCtrlC:
		editor.finishInsert()
	case tea.KeyEnter:
		editor.newline()
	case tea.KeyBackspace:
		if editor.col == 0 && editor.line > 0 {
			editor.linesRemoved(editor.line + 1)
		}
		editor.line, editor.col = editor.contents.deleteBefore(editor.line, editor.col)
		editor.changed()
	case tea.KeyTab:
		editor.typeText([]rune(indentText))
	case tea.KeyLeft:
		editor.col--
	case tea.KeyRight:
		editor.col++
	case tea.KeyUp:
		editor.line--
	case tea.KeyDown:
		editor.line++
	case tea.KeyHome:
		editor.col = 0
	case tea.KeyEnd:
		editor.col = len(editor.currentLine())
	case tea.KeyRunes, tea.KeySpace:
		editor.typeText(key.Runes)
	}
}

// typeText puts typed or pasted characters in at the cursor.
func (editor *Editor) typeText(characters []rune) {
	for index, character := range characters {
		switch {
		case character == '\r':
			editor.newline()
		case character == '\n':
			if index == 0 || characters[index-1] != '\r' {
				editor.newline()
			}
		default:
			editor.contents.insert(editor.line, editor.col, character)
			editor.col++
		}
	}
	editor.changed()
}

// newline splits the line at the cursor, keeping the line's indentation.
func (editor *Editor) newline() {
	indent := editor.contents.leadingSpace(editor.line)
	if editor.col < len(indent) {
		indent = indent[:editor.col]
	}
	editor.contents.split(editor.line, editor.col, indent)
	editor.linesInserted(editor.line + 2)
	editor.line++
	editor.col = len(indent)
	editor.changed()
}

// openLine starts typing on the command or search line, from whatever mode
// the editor is in, which is where it returns afterwards.
func (editor *Editor) openLine(line mode) {
	editor.lineReturn = editor.mode
	editor.mode = line
	editor.input = nil
}

func (editor *Editor) lineKey(key tea.KeyMsg) tea.Cmd {
	switch key.Type {
	case tea.KeyEsc, tea.KeyCtrlC:
		editor.mode = editor.lineReturn
	case tea.KeyEnter:
		entered := string(editor.input)
		wasMode := editor.mode
		editor.mode = editor.lineReturn
		if wasMode == searchMode {
			editor.lastSearch = entered
			editor.search(entered)
			return nil
		}
		return editor.runCommand(strings.TrimSpace(entered))
	case tea.KeyBackspace:
		if len(editor.input) == 0 {
			editor.mode = editor.lineReturn
		} else {
			editor.input = editor.input[:len(editor.input)-1]
		}
	case tea.KeyRunes, tea.KeySpace:
		editor.input = append(editor.input, key.Runes...)
	}
	return nil
}

func (editor *Editor) runCommand(command string) tea.Cmd {
	switch command {
	case "":
		return nil
	case "w":
		editor.save()
	case "q":
		if editor.modified() {
			editor.message = "there are unsaved changes: :w to save them, or :q! to quit without saving"
			return nil
		}
		return tea.Quit
	case "q!":
		return tea.Quit
	case "run":
		editor.run()
	case "debug":
		editor.startDebugging()
	case "test":
		editor.test()
	case "close":
		editor.output = nil
		editor.stopDebugging()
	case "wq", "x":
		if editor.save() {
			return tea.Quit
		}
	default:
		editor.message = fmt.Sprintf(":%s is not a command; the commands are :run :test :debug :close :w :q :wq :q!", command)
	}
	return nil
}

func (editor *Editor) save() bool {
	text := editor.contents.text()
	if writeError := os.WriteFile(editor.path, []byte(text), 0o644); writeError != nil {
		editor.message = fmt.Sprintf("couldn't save %s: %v", editor.path, writeError)
		return false
	}
	editor.savedText = text
	editor.message = fmt.Sprintf("saved %s (%d lines)", filepath.Base(editor.path), len(editor.contents.lines))
	return true
}

func (editor *Editor) search(term string) {
	if term == "" {
		editor.message = "nothing to search for yet: press / and type what to find"
		return
	}
	line, col, found := editor.contents.find(term, editor.line, editor.col)
	if !found {
		editor.message = fmt.Sprintf("%q is not in this file", term)
		return
	}
	editor.line, editor.col = line, col
}

func (editor *Editor) startInsert() {
	start := snapshot{editor.contents.copy(), editor.line, editor.col}
	editor.insertStart = &start
	editor.mode = insertMode
}

// finishInsert returns to normal mode. Everything typed in one visit to insert
// mode is undone together, by one u.
func (editor *Editor) finishInsert() {
	editor.mode = normalMode
	editor.col--
	if editor.insertStart != nil && editor.insertStart.contents.text() != editor.contents.text() {
		editor.undoHistory = append(editor.undoHistory, *editor.insertStart)
	}
	editor.insertStart = nil
}

// remember records the buffer before a change made in normal mode.
func (editor *Editor) remember() {
	editor.undoHistory = append(editor.undoHistory, snapshot{editor.contents.copy(), editor.line, editor.col})
}

func (editor *Editor) forgetLast() {
	editor.undoHistory = editor.undoHistory[:len(editor.undoHistory)-1]
}

func (editor *Editor) undo() {
	if len(editor.undoHistory) == 0 {
		editor.message = "nothing to undo"
		return
	}
	last := editor.undoHistory[len(editor.undoHistory)-1]
	editor.undoHistory = editor.undoHistory[:len(editor.undoHistory)-1]
	editor.contents, editor.line, editor.col = last.contents, last.line, last.col
	editor.changed()
}

func (editor *Editor) changed() {
	editor.analyse()
}

func (editor *Editor) currentLine() []rune {
	return editor.contents.lines[editor.line]
}

// clampCursor keeps the cursor inside the text. In normal mode it rests on a
// character; in insert mode it may also sit just after the last one.
func (editor *Editor) clampCursor() {
	editor.line = max(0, min(editor.line, len(editor.contents.lines)-1))
	limit := len(editor.currentLine())
	if editor.mode == normalMode && limit > 0 {
		limit--
	}
	editor.col = max(0, min(editor.col, limit))
}

func (editor *Editor) textRows() int {
	return max(1, editor.height-reservedRows-editor.outputRows())
}

func (editor *Editor) scrollToCursor() {
	rows := editor.textRows()
	if editor.line < editor.topLine {
		editor.topLine = editor.line
	}
	if editor.line >= editor.topLine+rows {
		editor.topLine = editor.line - rows + 1
	}
	columns := max(1, editor.textWidth()-editor.gutterWidth())
	if editor.col < editor.leftCol {
		editor.leftCol = editor.col
	}
	if editor.col >= editor.leftCol+columns {
		editor.leftCol = editor.col - columns + 1
	}
}
