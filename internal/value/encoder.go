package value

import (
	"fmt"
	"strings"
	"unicode"
)

// Encoder is the boundary between the outside world and the substrate
// (chapter 6): it turns text into encodings. It knows nothing about volumes or
// spaces. An encoder is an ordinary value: immutable and deterministic, so it
// may be a const.
//
// Its labels are declared, so that every choice it makes is visible: label k
// gets its own block of cells indexes, ((k-1) * cells + 1) to (k * cells), and
// its width (the highest index it uses) is the number of labels times cells,
// known before anything runs.
type Encoder struct {
	Split  string // "word" or "character": how input is cut into steps
	Cells  int    // indexes for each label
	labels []string
}

// Splits are the ways an encoder can cut input into steps.
var Splits = []string{"word", "character"}

// NewEncoder makes an encoder, or explains why one can't be made.
func NewEncoder(split string, cells Int, labels string) (*Encoder, error) {
	if split != "word" && split != "character" {
		return nil, fmt.Errorf("an encoder splits its input by \"word\" or by \"character\", not by %q", split)
	}
	if cells.number.Sign() <= 0 || !cells.number.IsInt64() || cells.number.Int64() > MaxCells {
		return nil, fmt.Errorf("an encoder gives each label at least 1 cell, but cells is %s", cells.Show())
	}
	encoder := &Encoder{Split: split, Cells: int(cells.number.Int64())}
	seen := map[string]bool{}
	for _, label := range encoder.cut(labels) {
		if seen[label] {
			return nil, fmt.Errorf("%q is among the labels twice, but each label must have indexes of its own", label)
		}
		seen[label] = true
		encoder.labels = append(encoder.labels, label)
	}
	if len(encoder.labels) == 0 {
		return nil, fmt.Errorf("an encoder needs at least one label: write them as text, split as its input is, as in labels: \"apple red\"")
	}
	if encoder.Width() > MaxCells {
		return nil, fmt.Errorf("an encoder can use at most %d indexes for now, but this one would use %d", MaxCells, encoder.Width())
	}
	return encoder, nil
}

// cut splits text into steps: words, separated by white space, or characters.
func (encoder *Encoder) cut(text string) []string {
	if encoder.Split == "word" {
		return strings.FieldsFunc(text, unicode.IsSpace)
	}
	var characters []string
	for _, character := range text {
		characters = append(characters, string(character))
	}
	return characters
}

// Width is the highest index the encoder uses.
func (encoder *Encoder) Width() int { return len(encoder.labels) * encoder.Cells }

// Labels gives the encoder's labels, in order.
func (encoder *Encoder) Labels() []string { return append([]string(nil), encoder.labels...) }

// Label gives the encoding for one label, coming from source.
func (encoder *Encoder) Label(label string, source Source) (Encoding, error) {
	for position, candidate := range encoder.labels {
		if candidate == label {
			indexes := make([]int, encoder.Cells)
			for offset := range indexes {
				indexes[offset] = position*encoder.Cells + offset + 1
			}
			return Encoding{Indexes: indexes, Label: label, Source: source}, nil
		}
	}
	return Encoding{}, fmt.Errorf("%q is not one of the encoder's labels, which are %s", label, encoder.showLabels())
}

// Encode cuts text into steps and gives an encoding for each. Every step's
// source says where in the program the text was encoded and which step it is.
func (encoder *Encoder) Encode(text string, at Source) (List, error) {
	encodings := List{Of: EncodingType}
	for step, label := range encoder.cut(text) {
		source := at
		source.Step, source.Split = step+1, encoder.Split
		encoding, problem := encoder.Label(label, source)
		if problem != nil {
			return List{}, fmt.Errorf("can't encode %s %d of the text: %w", encoder.Split, step+1, problem)
		}
		encodings.Items = append(encodings.Items, encoding)
	}
	return encodings, nil
}

// showLabels gives the labels for a message: the first dozen, and how many more.
func (encoder *Encoder) showLabels() string {
	var quoted []string
	for index, label := range encoder.labels {
		if index == 12 {
			quoted = append(quoted, fmt.Sprintf("and %d more", len(encoder.labels)-12))
			break
		}
		quoted = append(quoted, fmt.Sprintf("%q", label))
	}
	return strings.Join(quoted, ", ")
}

func (*Encoder) Type() Type { return EncoderType }

// Show gives the encoder as it would be made.
func (encoder *Encoder) Show() string {
	joiner := " "
	if encoder.Split == "character" {
		joiner = ""
	}
	return fmt.Sprintf("Encoder(split: %q, cells: %d, labels: %q)", encoder.Split, encoder.Cells,
		strings.Join(encoder.labels, joiner))
}

// Source is where something came from (chapter 6.2, and the system contract's
// CON-9). Sources begin at the encoder, the only part of a program that knows
// where its input came from; an assembly's source is where it was written.
type Source struct {
	Line  int // where in the program it happened
	Col   int
	Split string // for an encoding: "word" or "character", or "" for a label asked for by name
	Step  int    // for an encoding: which step of the input, counted from 1

	// For an assembly: written by the program, and by which function, if any.
	Written  bool
	Function string
	CallLine int
}

func (Source) Type() Type { return SourceType }

// Show gives a source in words: line 12, word 2; written on line 30, in
// learn_pair (called on line 41).
func (source Source) Show() string {
	switch {
	case source.Written && source.Function != "":
		return fmt.Sprintf("written on line %d, in %s (called on line %d)", source.Line, source.Function, source.CallLine)
	case source.Written:
		return fmt.Sprintf("written on line %d", source.Line)
	case source.Split == "":
		return fmt.Sprintf("line %d, by label", source.Line)
	}
	return fmt.Sprintf("line %d, %s %d", source.Line, source.Split, source.Step)
}

// Encoding is one step of encoded input: indexes that belong to no volume or
// space yet, the label they stand for, and where they came from.
type Encoding struct {
	Indexes []int
	Label   string
	Source  Source
}

func (Encoding) Type() Type { return EncodingType }

// Show gives an encoding: "red" {2} from line 12, word 2.
func (encoding Encoding) Show() string {
	parts := make([]string, len(encoding.Indexes))
	for index, cell := range encoding.Indexes {
		parts[index] = fmt.Sprint(cell)
	}
	return fmt.Sprintf("%q {%s} from %s", encoding.Label, strings.Join(parts, ", "), encoding.Source.Show())
}

// List is an ordered list of values of one type, counted from 1. So far lists
// are made by encoders: a List of Encodings, one for each step of input.
type List struct {
	Of    Type
	Items []Value
}

func (list List) Type() Type { return ListType(list.Of) }

// At gives the item at a position counted from 1, or explains why there isn't one.
func (list List) At(position Int) (Value, error) {
	if !position.number.IsInt64() || position.number.Int64() < 1 || position.number.Int64() > int64(len(list.Items)) {
		if len(list.Items) == 0 {
			return nil, fmt.Errorf("the list is empty, so it has no item %s", position.Show())
		}
		return nil, fmt.Errorf("position %s is outside the list (1..%d)", position.Show(), len(list.Items))
	}
	return list.Items[position.number.Int64()-1], nil
}

// Show gives the list as its items, in brackets.
func (list List) Show() string {
	parts := make([]string, len(list.Items))
	for index, item := range list.Items {
		parts[index] = item.Show()
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
