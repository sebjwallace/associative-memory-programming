// Package value holds AMP's values and the exact arithmetic on them. There is
// no floating point (chapter 3.2): an Int is a whole number of any size, and a
// Ratio is an exact fraction, so every result is the same on every machine.
package value

import (
	"fmt"
	"math/big"
)

// Kind is what sort of type a type is.
type Kind int

const (
	NoKind Kind = iota // not a type: marks a value whose type couldn't be worked out
	IntKind
	RatioKind
	TextKind
	BoolKind
	VolumeKind
	SpaceKind
	PaletteKind
	CellSetKind
	EncoderKind
	EncodingKind
	ListKind
	AssemblyKind
	SourceKind
	ResultKind
	HeatKind
	StepKind // a step of a completion, as tools show it; not a type a program can name
)

var kindNames = map[Kind]string{
	IntKind: "Int", RatioKind: "Ratio", TextKind: "Text", BoolKind: "Bool",
	VolumeKind: "Volume", SpaceKind: "Space", PaletteKind: "Palette", CellSetKind: "CellSet",
	EncoderKind: "Encoder", EncodingKind: "Encoding", ListKind: "List", AssemblyKind: "Assembly", SourceKind: "Source",
	ResultKind: "Result", HeatKind: "Heat", StepKind: "Completion",
}

// Type is a type a value can have. Types that belong to a volume, such as
// CellSet[fruit], carry the volume's name; two such types are the same only
// when their volumes are (chapter 3.3).
type Type struct {
	Kind   Kind
	Volume string // the volume or space a CellSet belongs to, or a List's CellSets do
	Of     Kind   // for a List, the kind of its items
}

var (
	NoType       = Type{}
	IntType      = Type{Kind: IntKind}
	RatioType    = Type{Kind: RatioKind}
	TextType     = Type{Kind: TextKind}
	BoolType     = Type{Kind: BoolKind}
	VolumeType   = Type{Kind: VolumeKind}
	SpaceType    = Type{Kind: SpaceKind}
	PaletteType  = Type{Kind: PaletteKind}
	EncoderType  = Type{Kind: EncoderKind}
	EncodingType = Type{Kind: EncodingKind}
	SourceType   = Type{Kind: SourceKind}
)

// BelongsToHolder reports whether values of the type belong to a volume or
// space, and name it: CellSet[fruit], Assembly[fruit].
func (valueType Type) BelongsToHolder() bool {
	switch valueType.Kind {
	case CellSetKind, AssemblyKind, ResultKind, HeatKind:
		return true
	}
	return false
}

// ListType is the type of a list of items of a type: List[Encoding].
func ListType(of Type) Type { return Type{Kind: ListKind, Of: of.Kind, Volume: of.Volume} }

// Item gives the type of a list's items.
func (valueType Type) Item() Type { return Type{Kind: valueType.Of, Volume: valueType.Volume} }

// HoldsCells reports whether values of the type hold cells: volumes and spaces.
func (valueType Type) HoldsCells() bool {
	return valueType.Kind == VolumeKind || valueType.Kind == SpaceKind
}

// CellSetType is the type of a cell set in the named volume: CellSet[fruit].
func CellSetType(volume string) Type { return Type{Kind: CellSetKind, Volume: volume} }

// IsNumber reports whether the type is Int or Ratio.
func (valueType Type) IsNumber() bool {
	return valueType.Kind == IntKind || valueType.Kind == RatioKind
}

// Describe gives the type as it reads in a sentence: "an Int", "a Ratio",
// "a CellSet of fruit".
func (valueType Type) Describe() string {
	switch valueType.Kind {
	case IntKind:
		return "an Int"
	case CellSetKind:
		return "a CellSet of " + valueType.Volume
	case AssemblyKind:
		return "an Assembly of " + valueType.Volume
	case ResultKind, HeatKind:
		return "a " + kindNames[valueType.Kind] + " of " + valueType.Volume
	case EncoderKind, EncodingKind:
		return "an " + valueType.String()
	}
	return "a " + valueType.String()
}

// Known reports whether the type was worked out.
func (valueType Type) Known() bool { return valueType.Kind != NoKind }

// String gives the type as it is written: Int, CellSet[fruit], List[Encoding].
func (valueType Type) String() string {
	if valueType.Kind == ListKind {
		return "List[" + valueType.Item().String() + "]"
	}
	name := kindNames[valueType.Kind]
	if valueType.Volume != "" {
		name += "[" + valueType.Volume + "]"
	}
	return name
}

// Value is a value of a running program. Values are immutable (chapter 4.1):
// every operation makes a new one.
type Value interface {
	Type() Type
	// Show gives the value as AMT and AMX display it.
	Show() string
}

type Int struct{ number *big.Int }
type Ratio struct{ fraction *big.Rat }
type Text struct{ text string }
type Bool struct{ truth bool }

func (Int) Type() Type   { return IntType }
func (Ratio) Type() Type { return RatioType }
func (Text) Type() Type  { return TextType }
func (Bool) Type() Type  { return BoolType }

func (whole Int) Show() string { return whole.number.String() }

// Show gives a ratio as a fraction in its lowest terms, with its percentage
// when that is a whole number: 1/50 (2%).
func (ratio Ratio) Show() string {
	shown := ratio.fraction.RatString()
	percent := new(big.Rat).Mul(ratio.fraction, big.NewRat(100, 1))
	if percent.IsInt() {
		shown += fmt.Sprintf(" (%s%%)", percent.Num().String())
	}
	return shown
}

// String gives the text itself, without quotes.
func (text Text) String() string { return text.text }

// Show gives text in quotes, as it is written.
func (text Text) Show() string { return `"` + text.text + `"` }

func (truth Bool) Show() string {
	if truth.truth {
		return "true"
	}
	return "false"
}

// NewInt makes an Int from its decimal digits.
func NewInt(digits string) (Int, bool) {
	number, ok := new(big.Int).SetString(digits, 10)
	return Int{number}, ok
}

// NewPercent makes the Ratio written as digits%, so "2" gives 1/50.
func NewPercent(digits string) (Ratio, bool) {
	number, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return Ratio{}, false
	}
	return Ratio{new(big.Rat).SetFrac(number, big.NewInt(100))}, true
}

// NewRatio makes the Ratio numerator/denominator. The denominator must not be 0.
func NewRatio(numerator, denominator Int) (Ratio, error) {
	if denominator.number.Sign() == 0 {
		return Ratio{}, fmt.Errorf("a ratio's second number can't be 0: Ratio(%s, 0) has no value", numerator.Show())
	}
	return Ratio{new(big.Rat).SetFrac(numerator.number, denominator.number)}, nil
}

func NewText(text string) Text { return Text{text} }
func NewBool(truth bool) Bool  { return Bool{truth} }

// Small gives a whole number as a Go int, when it is small enough to be one.
func (whole Int) Small() (int, bool) {
	if !whole.number.IsInt64() || whole.number.Int64() > 1<<40 || whole.number.Int64() < -(1<<40) {
		return 0, false
	}
	return int(whole.number.Int64()), true
}

// Compare compares a whole number with a Go int: -1, 0 or 1.
func (whole Int) Compare(other int) int { return whole.number.Cmp(big.NewInt(int64(other))) }

// Truth gives the Go bool of a Bool.
func (truth Bool) Truth() bool { return truth.truth }
