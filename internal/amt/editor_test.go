package amt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// openEditor opens a file holding text in a temporary folder, sized like a
// small terminal.
func openEditor(t *testing.T, text string) *Editor {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fruit.amp")
	if text != "" {
		if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
			t.Fatal(writeError)
		}
	}
	editor, openError := Open(path)
	if openError != nil {
		t.Fatal(openError)
	}
	editor.Update(tea.WindowSizeMsg{Width: 100, Height: 12})
	return editor
}

func windowSize(width, height int) tea.WindowSizeMsg {
	return tea.WindowSizeMsg{Width: width, Height: height}
}

// press sends keys to the editor. Each item is either a named key, written
// <esc>, <enter>, <backspace>, <tab>, <ctrl+c>, <left>, <down> and so on, or
// plain characters, each sent as typed.
func press(editor *Editor, keys ...string) tea.Cmd {
	named := map[string]tea.KeyType{
		"<esc>": tea.KeyEsc, "<enter>": tea.KeyEnter, "<backspace>": tea.KeyBackspace,
		"<tab>": tea.KeyTab, "<ctrl+c>": tea.KeyCtrlC, "<left>": tea.KeyLeft, "<right>": tea.KeyRight,
		"<up>": tea.KeyUp, "<down>": tea.KeyDown,
	}
	var last tea.Cmd
	for _, key := range keys {
		if keyType, isNamed := named[key]; isNamed {
			_, last = editor.Update(tea.KeyMsg{Type: keyType})
			continue
		}
		for _, character := range key {
			message := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{character}}
			if character == ' ' {
				message.Type = tea.KeySpace
			}
			_, last = editor.Update(message)
		}
	}
	return last
}

func expectText(t *testing.T, editor *Editor, expected string) {
	t.Helper()
	if found := editor.contents.text(); found != expected {
		t.Errorf("text is %q, expected %q", found, expected)
	}
}

func quits(command tea.Cmd) bool {
	if command == nil {
		return false
	}
	_, isQuit := command().(tea.QuitMsg)
	return isQuit
}

func TestTypingInInsertMode(t *testing.T) {
	editor := openEditor(t, "")
	press(editor, "i", "let fruit_count: Int = 200", "<enter>", "const share: Ratio = 2%", "<esc>")
	expectText(t, editor, "let fruit_count: Int = 200\nconst share: Ratio = 2%\n")
	if editor.mode != normalMode {
		t.Errorf("esc should return to normal mode, got %v", editor.mode)
	}
}

func TestEnterKeepsIndentation(t *testing.T) {
	editor := openEditor(t, "fn find() -> Int {\n")
	press(editor, "$", "a", "<enter>", "<tab>", "let size: Int = 1", "<enter>", "return size", "<esc>")
	expectText(t, editor, "fn find() -> Int {\n   let size: Int = 1\n   return size\n")
}

func TestNormalModeEditingAndUndo(t *testing.T) {
	editor := openEditor(t, "let apple: Int = 1\nlet cherry: Int = 2\nlet lemon: Int = 3\n")
	press(editor, "j", "dd")
	expectText(t, editor, "let apple: Int = 1\nlet lemon: Int = 3\n")
	press(editor, "x")
	expectText(t, editor, "let apple: Int = 1\net lemon: Int = 3\n")
	press(editor, "o", "let plum: Int = 4", "<esc>")
	expectText(t, editor, "let apple: Int = 1\net lemon: Int = 3\nlet plum: Int = 4\n")

	press(editor, "u") // the whole visit to insert mode, including the new line
	expectText(t, editor, "let apple: Int = 1\net lemon: Int = 3\n")
	press(editor, "u", "u")
	expectText(t, editor, "let apple: Int = 1\nlet cherry: Int = 2\nlet lemon: Int = 3\n")
	press(editor, "u")
	if editor.message != "nothing to undo" {
		t.Errorf("undoing past the start should say so, got %q", editor.message)
	}
}

func TestBackspaceJoinsLines(t *testing.T) {
	editor := openEditor(t, "let apple\n: Int = 1\n")
	press(editor, "j", "i", "<backspace>", "<esc>")
	expectText(t, editor, "let apple: Int = 1\n")
}

func TestCursorStaysInsideText(t *testing.T) {
	editor := openEditor(t, "let apple: Int = 1\nfn\n")
	press(editor, "$")
	if editor.col != 17 {
		t.Errorf("$ in normal mode should rest on the last character, col 17, got %d", editor.col)
	}
	press(editor, "j")
	if editor.line != 1 || editor.col != 1 {
		t.Errorf("moving to a shorter line should pull the cursor in, got line %d col %d", editor.line, editor.col)
	}
	press(editor, "j", "j", "l", "l")
	if editor.line != 1 || editor.col != 1 {
		t.Errorf("moving past the end should stop there, got line %d col %d", editor.line, editor.col)
	}
}

func TestSearchFindsAndWraps(t *testing.T) {
	editor := openEditor(t, "let apple: Int = 1\nlet lemon: Int = 2\nlet apple_count: Int = 3\n")
	press(editor, "/", "apple", "<enter>")
	if editor.line != 0 || editor.col != 4 {
		t.Errorf("search should find the apple after the cursor, at line 1 col 5, got line %d col %d", editor.line+1, editor.col+1)
	}
	press(editor, "n")
	if editor.line != 2 || editor.col != 4 {
		t.Errorf("n should find the next apple, at line 3 col 5, got line %d col %d", editor.line+1, editor.col+1)
	}
	press(editor, "n")
	if editor.line != 0 || editor.col != 4 {
		t.Errorf("n should wrap round to the first apple, got line %d col %d", editor.line+1, editor.col+1)
	}
	press(editor, "/", "plum", "<enter>")
	if !strings.Contains(editor.message, "not in this file") {
		t.Errorf("a missing term should say so, got %q", editor.message)
	}
}

func TestSaveAndQuit(t *testing.T) {
	editor := openEditor(t, "")
	press(editor, "i", "let apple: Int = 1", "<esc>")
	if quits(press(editor, ":q", "<enter>")) {
		t.Fatal(":q should refuse while there are unsaved changes")
	}
	if !strings.Contains(editor.message, "unsaved changes") {
		t.Errorf(":q should explain why it did not quit, got %q", editor.message)
	}
	if !quits(press(editor, ":wq", "<enter>")) {
		t.Fatal(":wq should quit after saving")
	}
	saved, _ := os.ReadFile(editor.path)
	if string(saved) != "let apple: Int = 1\n" {
		t.Errorf("saved %q", saved)
	}
}

func TestQuitWithoutSaving(t *testing.T) {
	editor := openEditor(t, "let apple: Int = 1\n")
	press(editor, "x")
	if !quits(press(editor, ":q!", "<enter>")) {
		t.Fatal(":q! should quit even with unsaved changes")
	}
	saved, _ := os.ReadFile(editor.path)
	if string(saved) != "let apple: Int = 1\n" {
		t.Errorf("the file should be unchanged, got %q", saved)
	}
}

func TestUnknownCommandExplainsItself(t *testing.T) {
	editor := openEditor(t, "")
	press(editor, ":plum", "<enter>")
	if !strings.Contains(editor.message, ":plum is not a command") {
		t.Errorf("got %q", editor.message)
	}
}

func TestProblemsAreShownAndFollowEdits(t *testing.T) {
	editor := openEditor(t, "let note: Text = \"apple\n")
	view := editor.View()
	if !strings.Contains(view, "1 problem") || !strings.Contains(view, "line 1, col 18: this text is never closed") {
		t.Errorf("the problem should be counted and explained:\n%s", view)
	}
	press(editor, "$", "a", "\"", "<esc>")
	view = editor.View()
	if !strings.Contains(view, "no problems") {
		t.Errorf("closing the text should clear the problem:\n%s", view)
	}
}

func TestViewShowsModeFileAndHints(t *testing.T) {
	editor := openEditor(t, "let apple: Int = 1\n")
	view := editor.View()
	for _, expected := range []string{"NORMAL", "fruit.amp", "line 1, col 1", "i insert", "dd delete line"} {
		if !strings.Contains(view, expected) {
			t.Errorf("normal mode view should show %q:\n%s", expected, view)
		}
	}
	press(editor, "i")
	view = editor.View()
	if !strings.Contains(view, "INSERT") || !strings.Contains(view, "esc normal mode") {
		t.Errorf("insert mode view should show its mode and hints:\n%s", view)
	}
	press(editor, "x", "<esc>")
	if !strings.Contains(editor.View(), "[changed]") {
		t.Errorf("a changed file should say so in the status line:\n%s", editor.View())
	}
}

func TestNewFileIsExplained(t *testing.T) {
	editor := openEditor(t, "")
	if !strings.Contains(editor.message, "new file") {
		t.Errorf("opening a missing file should say it is new, got %q", editor.message)
	}
}

func TestCharactersArrivingTogetherAreEachHandled(t *testing.T) {
	editor := openEditor(t, "let apple: Int = 1\nlet cherry: Int = 2\n")
	// One message holding several characters, as Bubble Tea sends a burst.
	editor.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("jxxxiplum")})
	expectText(t, editor, "let apple: Int = 1\nplum cherry: Int = 2\n")
	if editor.mode != insertMode {
		t.Errorf("the i in the burst should have started insert mode, got %v", editor.mode)
	}
}

func TestPasteInNormalModeIsText(t *testing.T) {
	editor := openEditor(t, "let apple: Int = 1\n")
	editor.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("dd // pasted"), Paste: true})
	expectText(t, editor, "dd // pastedlet apple: Int = 1\n")
	press(editor, "u")
	expectText(t, editor, "let apple: Int = 1\n")
}

func TestRunShowsEveryValue(t *testing.T) {
	editor := openEditor(t, "const fruit_count: Int = 200\nlet share: Ratio = 2%\nlet many: Bool = fruit_count > 100\n")
	press(editor, ":run", "<enter>")
	view := editor.View()
	for _, expected := range []string{
		"ran: 3 values",
		"const fruit_count: Int = 200",
		"let share: Ratio       = 1/50 (2%)",
		"let many: Bool         = true",
		":close",
	} {
		if !strings.Contains(view, expected) {
			t.Errorf("the output should show %q:\n%s", expected, view)
		}
	}
	press(editor, ":close", "<enter>")
	if strings.Contains(editor.View(), "ran: 3 values") {
		t.Errorf(":close should close the output")
	}
}

func TestRunUsesTheTextAsItStandsAndRefusesWithProblems(t *testing.T) {
	editor := openEditor(t, "let apple_count: Int = 3\n")
	press(editor, "o", `let total: Int = apple_count + "two"`, "<esc>", ":run", "<enter>")
	view := editor.View()
	if !strings.Contains(view, "can't run yet: 1 problem to fix first") || !strings.Contains(view, "line 2, col 18: can't add an Int and a Text") {
		t.Errorf("running with a problem should list it instead:\n%s", view)
	}
	press(editor, "dd", ":run", "<enter>")
	if !strings.Contains(editor.View(), "let apple_count: Int = 3") {
		t.Errorf("running unsaved text should run what is on screen:\n%s", editor.View())
	}
}

func TestRunReportsWhereItStopped(t *testing.T) {
	editor := openEditor(t, "let nothing: Ratio = 0%\nlet broken: Ratio = 1% / nothing\n")
	press(editor, ":run", "<enter>")
	view := editor.View()
	if !strings.Contains(view, "stopped at line 2, after 1 value") || !strings.Contains(view, "can't divide 1/100 (1%) by 0") {
		t.Errorf("a failure while running should say where and why:\n%s", view)
	}
}

func TestTypeProblemsShowAsYouType(t *testing.T) {
	editor := openEditor(t, "")
	press(editor, "i", "let apple_count: Int = 2%")
	if !strings.Contains(editor.View(), "declared as Int, but its value is a Ratio") {
		t.Errorf("a type problem should show while typing:\n%s", editor.View())
	}
}

func TestOutputScrollsInOutputMode(t *testing.T) {
	var text strings.Builder
	for index := 1; index <= 20; index++ {
		fmt.Fprintf(&text, "let apple_%d: Int = %d\n", index, index*10)
	}
	editor := openEditor(t, text.String()) // 12 rows high: the pane gets 6, so 5 values show
	press(editor, ":run", "<enter>")
	view := editor.View()
	if !strings.Contains(view, "lines 1–5 of 20") || strings.Contains(view, "apple_6:") {
		t.Errorf("a long output should show its first lines and say how many there are:\n%s", view)
	}
	press(editor, "<tab>")
	if editor.mode != outputMode || !strings.Contains(editor.View(), "OUTPUT") {
		t.Fatalf("tab should move into the output, got %v", editor.mode)
	}
	press(editor, "jjjjjj")
	view = editor.View()
	if !strings.Contains(view, "apple_7: Int  = 70") || !strings.Contains(view, "lines 3–7 of 20") ||
		!strings.Contains(view, "output line 7 of 20") {
		t.Errorf("moving down should scroll the output to keep the selection in view:\n%s", view)
	}
	press(editor, "G")
	if !strings.Contains(editor.View(), "apple_20: Int = 200") || strings.Contains(editor.View(), "apple_15:") {
		t.Errorf("G should go to the last line:\n%s", editor.View())
	}
	press(editor, "g")
	if !strings.Contains(editor.View(), "apple_1: Int  = 10") {
		t.Errorf("g should go back to the first line:\n%s", editor.View())
	}
	press(editor, "<tab>")
	if editor.mode != normalMode {
		t.Errorf("tab again should return to the text, got %v", editor.mode)
	}
	press(editor, "j")
	if editor.line != 1 {
		t.Errorf("back in the text, j should move the text cursor, got line %d", editor.line+1)
	}
}

func TestTabWithoutOutputExplains(t *testing.T) {
	editor := openEditor(t, "let apple_count: Int = 3\n")
	press(editor, "<tab>")
	if editor.mode != normalMode || !strings.Contains(editor.message, ":run makes some") {
		t.Errorf("tab with no output should explain, got mode %v, message %q", editor.mode, editor.message)
	}
}

func TestOutputSaysWhenTheTextHasChanged(t *testing.T) {
	editor := openEditor(t, "let apple_count: Int = 3\n")
	press(editor, ":run", "<enter>")
	if strings.Contains(editor.View(), "has changed since") {
		t.Errorf("fresh output should not say it is out of date")
	}
	press(editor, "x")
	if !strings.Contains(editor.View(), "the text has changed since: :run again") {
		t.Errorf("after an edit, the output should say it is out of date:\n%s", editor.View())
	}
	press(editor, "u")
	if strings.Contains(editor.View(), "has changed since") {
		t.Errorf("undoing back to the text that ran should make the output current again")
	}
}
