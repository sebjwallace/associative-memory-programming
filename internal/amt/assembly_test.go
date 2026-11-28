package amt

import (
	"strings"
	"testing"
)

const writtenProgram = `const words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour")
let fruit: Volume = Volume(size: 16, density: 25%)
let apple: Assembly[fruit] = write fruit using words <"apple", "red", "sweet"> fixed
let cherry: Assembly[fruit] = write fruit using words <"cherry", "red", "sour">
let shared: CellSet[fruit] = apple.cells & cherry.cells
`

func TestAnAssemblyIsDrawnWithItsCells(t *testing.T) {
	editor := openEditor(t, writtenProgram)
	editor.Update(windowSize(120, 36))
	press(editor, ":debug", "<enter>", "nn")
	expectInView(t, editor, "line 3: apple = assembly 1 of fruit: fruit{1, 2, 3}, fixed, written on line 3",
		"assembly 1 of fruit: 3 cells, fixed, written on line 3", "z to enlarge")
}

func TestTheDebuggerShowsStructureAsItWasAtEachStep(t *testing.T) {
	editor := openEditor(t, writtenProgram)
	editor.Update(windowSize(120, 36))
	press(editor, ":debug", "<enter>", "G")
	expectInView(t, editor, "fruit: Volume (2 assemblies) = Volume(size: 16")
	// Back at the first write, fruit held one assembly: stepping back must not
	// show structure written later.
	press(editor, "NNN") // from the end: back to shared, cherry, then apple
	expectInView(t, editor, "line 3: apple =", "fruit: Volume (1 assembly) = Volume(size: 16")
	press(editor, "k") // select fruit
	expectInView(t, editor, "1 assembly binding 3 of its 16 cells")
	press(editor, "N")
	expectInView(t, editor, "line 2: fruit = Volume(size: 16, density: 25%)")
	if view := editor.View(); !strings.Contains(view, "fruit: Volume = Volume(size: 16") {
		t.Errorf("before anything was written, fruit should hold no structure:\n%s", view)
	}
}

func TestRunShowsTheStructureAVolumeEndedWith(t *testing.T) {
	editor := openEditor(t, writtenProgram)
	editor.Update(windowSize(120, 36))
	press(editor, ":run", "<enter>", "<tab>", "j")
	expectInView(t, editor, "let fruit: Volume (2 assemblies)", "2 assemblies binding 5 of its 16 cells")
}
