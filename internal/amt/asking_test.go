package amt

import "testing"

const askedProgram = `const words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour")
let fruit: Volume = Volume(size: 16, density: 25%)
let apple: Assembly[fruit] = write fruit using words <"apple", "red", "sweet">
let cherry: Assembly[fruit] = write fruit using words <"cherry", "red", "sour">
let red_asked: Result[fruit] = complete(fruit, fruit{words{"red"}})
let apple_asked: Result[fruit] = complete(fruit, fruit{words{"apple"}, 16})
let red_heat: Heat[fruit] = red_asked.heat
`

func TestAResultIsDrawnWithWhatItFoundAndItsHeat(t *testing.T) {
	editor := openEditor(t, askedProgram)
	editor.Update(windowSize(130, 36))
	press(editor, ":debug", "<enter>", "nnnn")
	expectInView(t, editor, "line 5: red_asked = nothing completed; tied: apple | cherry (1 cell each); heat: contested at fruit{2}")
	press(editor, "z") // dots, where heat has a mark of its own
	expectInView(t, editor, "◆ heat", " 1 · ◆ · · ")
	press(editor, "n")
	expectInView(t, editor, "completed to apple (1 given, 2 recalled); no ties; heat: unexplained at fruit{16}",
		" 1 ● ● ● · ", "13 · · · ◆ ")
	press(editor, "n")
	expectInView(t, editor, "1 cell with heat: contested at fruit{2}")
}

// A completion of three steps: apple is fixed and settles red; lemon then has
// more support for sour and yellow than cherry; nothing claims cell 16.
const steppedProgram = `const words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour lemon yellow")
let fruit: Volume = Volume(size: 16, density: 25%)
let apple: Assembly[fruit] = write fruit using words <"apple", "red", "sweet"> fixed
let cherry: Assembly[fruit] = write fruit using words <"cherry", "red", "sour">
let lemon: Assembly[fruit] = write fruit using words <"lemon", "yellow", "sour">
let mixed: Result[fruit] = complete(fruit, fruit{words.encode("red sour yellow"), 16})
`

func TestSteppingThroughACompletion(t *testing.T) {
	editor := openEditor(t, steppedProgram)
	editor.Update(windowSize(140, 40))
	press(editor, ":debug", "<enter>", "nnnn") // to lemon, line 5
	press(editor, "s")
	expectInView(t, editor, "line 6: completing the cue fruit{2, 5, 7, 16}", "completing, on line 6")
	press(editor, "s")
	expectInView(t, editor, "line 6, step 1 of 3: apple settles, over fruit{2, 5, 7, 16}; rivals: apple (fixed, 1 cell), cherry (2 cells), lemon (2 cells)",
		"completion, step 1 of 3")
	press(editor, "z") // the dots, where each kind of cell has a mark of its own
	// Four cells to a row: apple's (1, 2, 3) are found; sour (5), yellow (7) and 16 are still open.
	expectInView(t, editor, "◆ heat  ○ still open  ● found so far", " 1 ● ● ● · ", " 5 ○ · ○ · ", "13 · · · ○ ")
	press(editor, "s")
	expectInView(t, editor, "step 2 of 3: lemon settles, over fruit{5, 7, 16}; rivals: lemon (2 cells), cherry (1 cell)",
		" 5 ● ● ● · ", "13 · · · ○ ")
	press(editor, "s")
	expectInView(t, editor, "step 3 of 3: nothing claims fruit{16}, so it is unexplained heat", "13 · · · ◆ ")
	press(editor, "s")
	expectInView(t, editor, "the completion answers: completed to apple (1 given, 2 recalled), lemon (2 given, 1 recalled)", "heat: unexplained at fruit{16}")
	press(editor, "s")
	expectInView(t, editor, "line 6: mixed = completed to apple")
	// Back through it, step by step.
	press(editor, "SS")
	expectInView(t, editor, "step 3 of 3")
}

func TestSteppingOverACompletionGoesStraightToItsResult(t *testing.T) {
	editor := openEditor(t, steppedProgram)
	editor.Update(windowSize(140, 40))
	press(editor, ":debug", "<enter>", "nnnnn")
	expectInView(t, editor, "line 6: mixed = completed to apple")
	press(editor, "N")
	expectInView(t, editor, "line 5: lemon =")
}
