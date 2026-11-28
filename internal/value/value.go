// Package value holds AMP's values and the exact arithmetic on them. There is
// no floating point (chapter 3.2): an Int is a whole number of any size, and a
// Ratio is an exact fraction, so every result is the same on every machine.
package value

import (
	"fmt"
	"math/big"
)

// Type is a type a value can have. For now these are the ordinary types; AMP's
// own types (Volume, CellSet and the rest) come with later steps.
type Type string

const (
	IntType   Type = "Int"
	RatioType Type = "Ratio"
	TextType  Type = "Text"
	BoolType  Type = "Bool"
)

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

// Truth gives the Go bool of a Bool.
func (truth Bool) Truth() bool { return truth.truth }
