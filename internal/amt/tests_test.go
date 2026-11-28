package amt

import (
	"strings"
	"testing"
)

const testedProgram = `const words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour")
let fruit: Volume = Volume(size: 16, density: 25%)
let apple: Assembly[fruit] = write fruit using words <"apple", "red", "sweet">
let cherry: Assembly[fruit] = write fruit using words <"cherry", "red", "sour">

test "apple and cherry share red" {
   expect apple.cells & cherry.cells == fruit{words{"red"}}
}

test "red settles" {
   let red_asked: Result[fruit] = complete(fruit, fruit{words{"red"}})
   expect red_asked.settled
   expect red_asked.ties.size == 0
}
`

func TestTestsInAMT(t *testing.T) {
	editor := openEditor(t, testedProgram)
	editor.Update(windowSize(120, 36))
	press(editor, ":test", "<enter>")
	expectInView(t, editor, "tests: 1 passed, 1 failed", "✓ apple and cherry share red", "✗ red settles",
		"line 12: expect red_asked.settled, but it is false",
		"line 13: expect red_asked.ties.size == 0, but the left side is 2, and the right side is 0")
	// Enter on a failure goes to its line.
	press(editor, "<tab>", "jjj", "<enter>")
	if editor.mode != normalMode || editor.line != 12 {
		t.Errorf("enter on a failed expect should go to its line, 13; at line %d in %v", editor.line+1, editor.mode)
	}
}

func TestAllTestsPassing(t *testing.T) {
	editor := openEditor(t, strings.Replace(testedProgram, "expect red_asked.settled\n   expect red_asked.ties.size == 0",
		"expect red_asked.ties.size == 2", 1))
	editor.Update(windowSize(120, 36))
	press(editor, ":test", "<enter>")
	expectInView(t, editor, "tests: all 2 tests passed")
}

func TestNoTestsYet(t *testing.T) {
	editor := openEditor(t, "let apple_count: Int = 3\n")
	press(editor, ":test", "<enter>")
	expectInView(t, editor, "no tests yet")
}

func TestEnterGoesToTheLineOfAValue(t *testing.T) {
	editor := openEditor(t, testedProgram)
	editor.Update(windowSize(120, 36))
	press(editor, ":run", "<enter>", "<tab>", "jj", "<enter>")
	if editor.line != 2 {
		t.Errorf("enter on a value should go to the line that declares it, 3; at line %d", editor.line+1)
	}
}
