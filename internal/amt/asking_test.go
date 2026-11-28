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
