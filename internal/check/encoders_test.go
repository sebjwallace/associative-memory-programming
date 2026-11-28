package check

import (
	"strings"
	"testing"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
)

const fruitWords = `const words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour lemon yellow")` + "\n"

func TestEncoders(t *testing.T) {
	expectValues(t, fruitWords+`
const names: Encoder = Encoder(split: "word", cells: 4, labels: "apple cherry lemon")
const letters: Encoder = Encoder(split: "character", cells: 1, labels: "abc ")
let word_width: Int = words.width
let name_width: Int = names.width
`, map[string]string{
		"words":      `Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour lemon yellow")`,
		"letters":    `Encoder = Encoder(split: "character", cells: 1, labels: "abc ")`,
		"word_width": "Int = 7",
		"name_width": "Int = 12",
	})
}

func TestEncodingsCarryIndexesLabelsAndSources(t *testing.T) {
	expectValues(t, fruitWords+`
let red: Encoding = words{"red"}
let apple_line: List[Encoding] = words.encode("apple red sweet")
let first_word: Encoding = apple_line[1]
let step_count: Int = apple_line.size
let first_label: Text = first_word.label
`, map[string]string{
		"red":         `Encoding = "red" {2} from line 3, by label`,
		"apple_line":  `List[Encoding] = ["apple" {1} from line 4, word 1, "red" {2} from line 4, word 2, "sweet" {3} from line 4, word 3]`,
		"first_word":  `Encoding = "apple" {1} from line 4, word 1`,
		"step_count":  "Int = 3",
		"first_label": `Text = "apple"`,
	})
}

func TestEncodingsBecomeCellSets(t *testing.T) {
	expectValues(t, fruitWords+fruitVolume+`
let names: Encoder = Encoder(split: "word", cells: 4, labels: "apple cherry lemon")
let apple: CellSet[fruit] = fruit{words.encode("apple red sweet")}
let red: CellSet[fruit] = fruit{words{"red"}}
let apple_word: CellSet[fruit] = fruit{words.encode("apple red sweet")[1]}
let mixed: CellSet[fruit] = fruit{words{"lemon"}, 64}
let apple_name: CellSet[fruit] = fruit{names{"apple"}}
let lemon_name: CellSet[fruit] = fruit{names{"lemon"}}
let apple_is_red: Bool = red in apple
`, map[string]string{
		"apple":        "CellSet[fruit] = fruit{1, 2, 3}",
		"red":          "CellSet[fruit] = fruit{2}",
		"apple_word":   "CellSet[fruit] = fruit{1}",
		"mixed":        "CellSet[fruit] = fruit{6, 64}",
		"apple_name":   "CellSet[fruit] = fruit{1, 2, 3, 4}",
		"lemon_name":   "CellSet[fruit] = fruit{9, 10, 11, 12}",
		"apple_is_red": "Bool = true",
	})
}

func TestTheSameEncodingWorksWithAnyVolume(t *testing.T) {
	expectValues(t, fruitWords+fruitVolume+`
let other: Volume = Volume(size: 8, density: 50%)
let red: Encoding = words{"red"}
let red_in_fruit: CellSet[fruit] = fruit{red}
let red_in_other: CellSet[other] = other{red}
`, map[string]string{
		"red_in_fruit": "CellSet[fruit] = fruit{2}",
		"red_in_other": "CellSet[other] = other{2}",
	})
}

func TestEncodingIsCheckedBeforeRunning(t *testing.T) {
	expectProblem(t, fruitWords+`let plum: Encoding = words{"plum"}`, source.Checking, 2, 28, `"plum" is not one of the encoder's labels`)
	expectProblem(t, fruitWords+`let line: List[Encoding] = words.encode("apple plum")`, source.Checking, 2, 41,
		`can't encode word 2 of the text: "plum" is not one of the encoder's labels`)
	expectProblem(t, fruitWords+`let line: Encoding = words.encode("apple red")[3]`, source.Checking, 2, 48, "position 3 is outside the list (1..2)")
	expectProblem(t, fruitWords+"let small: Volume = Volume(size: 4, density: 50%)\n"+`let lemon: CellSet[small] = small{words{"lemon"}}`,
		source.Checking, 3, 35, `the encoding of "lemon" uses index 6, but small has 4 cells`)
}

func TestEncodingsKnownOnlyWhenRunningAreCheckedThen(t *testing.T) {
	program, problems := Source(`let words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red")` + "\n" +
		`let line: List[Encoding] = words.encode("apple plum")`)
	if len(problems) > 0 {
		t.Fatalf("words is a let, so its encodings can't be checked before running; got %v", problems)
	}
	if _, problem := program.Run(); problem == nil || problem.Start.Line != 2 || !strings.Contains(problem.Message, `"plum" is not one of`) {
		t.Errorf("expected the unknown word to be caught while running, on line 2, got %v", problem)
	}
}

func TestEncoderProblems(t *testing.T) {
	expectProblem(t, `const words: Encoder = Encoder(split: "line", cells: 1, labels: "a")`, source.Checking, 1, 24, `not by "line"`)
	expectProblem(t, `const words: Encoder = Encoder(split: "word", cells: 0, labels: "a")`, source.Checking, 1, 24, "at least 1 cell")
	expectProblem(t, `const words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red apple")`, source.Checking, 1, 24,
		`"apple" is among the labels twice`)
	expectProblem(t, `const words: Encoder = Encoder(split: "word", cells: 1, labels: "  ")`, source.Checking, 1, 24, "at least one label")
	expectProblem(t, `const words: Encoder = Encoder(split: "word", labels: "a")`, source.Checking, 1, 24, "Encoder takes 3 values")
	expectProblem(t, fruitWords+`let line: List[Encoding] = words.encode(3)`, source.Checking, 2, 41, ".encode encodes text")
	expectProblem(t, fruitWords+`let red: Encoding = words{"red", "sour"}`, source.Checking, 2, 21, "the encoding of one label")
	expectProblem(t, fruitWords+`let red: Encoding = words{2}`, source.Checking, 2, 27, "a label is text, in quotes")
	expectProblem(t, fruitWords+`let red: Encoding = words.decode("red")`, source.Checking, 2, 27, "an Encoder has no method called decode")
	expectProblem(t, fruitWords+`let same: Bool = words{"red"} == words{"red"}`, source.Checking, 2, 18, "can't compare Encoding values")
	expectProblem(t, fruitWords+`let one: Int = 3[1]`, source.Checking, 2, 16, "[ ] picks an item from a list, but this is an Int")
	expectProblem(t, `let counts: List[Volume] = 1`, source.Checking, 1, 18, "a List can't hold Volumes yet")
	expectProblem(t, `let counts: List = 1`, source.Checking, 1, 13, "written in brackets: List[Encoding]")
}

const lettersOnAPage = `const alphabet: Text = "abcdefghijklmnopqrstuvwxyz "
const letters: Encoder = Encoder(split: "character", cells: 1, labels: alphabet)
const shown_as: Palette = Palette(alphabet)
let page: Space = Space(shape: [8, 2], palette: shown_as, density: 0 to 1)
`

func TestLayingTextOntoAPage(t *testing.T) {
	// "red" from (3, 2): points 11, 12 and 13, each holding its letter.
	expectValues(t, lettersOnAPage+`
let apple: CellSet[page] = page.lay(letters.encode("apple"), 1, 1)
let red: CellSet[page] = page.lay(letters.encode("red"), 3, 2)
let same_as_by_hand: Bool = red == page.at(3, 2) & page.of("r") + page.at(4, 2) & page.of("e") + page.at(5, 2) & page.of("d")
`, map[string]string{
		"same_as_by_hand": "Bool = true",
	})
}

func TestLayingIsCheckedBeforeRunning(t *testing.T) {
	expectProblem(t, lettersOnAPage+`let long: CellSet[page] = page.lay(letters.encode("pineapple"), 1, 1)`, source.Checking, 5, 27,
		"9 steps laid from (1, 1) along the first dimension (across) would run to 9, past page's edge at 8")
	expectProblem(t, lettersOnAPage+`let off: CellSet[page] = page.lay(letters.encode("a"), 9, 1)`, source.Checking, 5, 56,
		"coordinate 9 is outside page, which runs 1..8 across")
	expectProblem(t, lettersOnAPage+`const wide: Encoder = Encoder(split: "character", cells: 2, labels: alphabet)`+"\n"+
		`let thick: CellSet[page] = page.lay(wide.encode("z"), 1, 1)`, source.Checking, 6, 28,
		`the encoding of "z" uses index 51, but each point of page holds 27 cells`)
	expectProblem(t, lettersOnAPage+`let wrong: CellSet[page] = page.lay(3, 1, 1)`, source.Checking, 5, 37, ".lay lays a list of encodings")
}
