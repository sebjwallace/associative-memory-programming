package value

import (
	"fmt"
	"math/big"
)

// Operator is an operator between two values, or before one.
type Operator string

const (
	Add          Operator = "+" // and union, for cell sets
	Subtract     Operator = "-" // and difference
	Multiply     Operator = "*"
	Divide       Operator = "/"
	Intersect    Operator = "&"
	Differ       Operator = "^" // symmetric difference
	Equal        Operator = "=="
	NotEqual     Operator = "!="
	Less         Operator = "<"
	LessEqual    Operator = "<="
	Greater      Operator = ">"
	GreaterEqual Operator = ">="
	In           Operator = "in"
)

var numberVerbs = map[Operator]string{
	Add: "add", Subtract: "subtract", Multiply: "multiply", Divide: "divide",
	Equal: "compare", NotEqual: "compare", Less: "compare", LessEqual: "compare",
	Greater: "compare", GreaterEqual: "compare",
}

var cellSetVerbs = map[Operator]string{
	Add: "join", Subtract: "take", Intersect: "intersect", Differ: "find the difference between",
	Equal: "compare", NotEqual: "compare", In: "look for",
}

var cellSetJoiners = map[Operator]string{
	Add: "with", Subtract: "from", Intersect: "with", Differ: "and",
	Equal: "with", NotEqual: "with", In: "in",
}

// BinaryType gives the type of left operator right, or explains why the two
// can't be used together. Types are never converted silently (chapter 2.6),
// and cell sets of different volumes never mix (chapter 5.5).
func BinaryType(operator Operator, left, right Type) (Type, error) {
	if left.Kind == CellSetKind || right.Kind == CellSetKind {
		return cellSetType(operator, left, right)
	}
	switch operator {
	case Intersect, Differ, In:
		return NoType, fmt.Errorf("%s works on cell sets, but these are %s and %s", operator, left.Describe(), right.Describe())
	}
	verb := numberVerbs[operator]
	switch {
	case left.HoldsCells() || right.HoldsCells():
		return NoType, fmt.Errorf("can't %s volumes or spaces with %s: each one is itself; to compare what they hold, "+
			"compare their sizes or their cell sets", verb, operator)
	case left.Kind == PaletteKind || right.Kind == PaletteKind:
		return NoType, fmt.Errorf("can't %s palettes with %s", verb, operator)
	case left.Kind == EncoderKind || left.Kind == EncodingKind || left.Kind == ListKind || left.Kind == AssemblyKind ||
		left.Kind == SourceKind || left.Kind == ResultKind || left.Kind == HeatKind:
		return NoType, fmt.Errorf("can't %s %s values with %s: compare what they hold, such as an encoding's label",
			verb, kindNames[left.Kind], operator)
	}
	if left != right {
		message := fmt.Sprintf("can't %s %s and %s with %s: AMP never converts between types silently",
			verb, left.Describe(), right.Describe(), operator)
		if left.IsNumber() && right.IsNumber() {
			message += "; to use a whole number as a ratio, write Ratio(n, 1)"
		}
		return NoType, fmt.Errorf("%s", message)
	}
	switch operator {
	case Equal, NotEqual:
		return BoolType, nil
	case Less, LessEqual, Greater, GreaterEqual:
		if left.IsNumber() {
			return BoolType, nil
		}
		return NoType, fmt.Errorf("can't use %s on %s values: only numbers are ordered", operator, left)
	case Divide:
		switch left {
		case RatioType:
			return RatioType, nil
		case IntType:
			return NoType, fmt.Errorf("can't divide Ints: the answer would have to be rounded, or quietly become a Ratio; " +
				"for the exact fraction, write Ratio(top, bottom)")
		}
	case Add, Subtract, Multiply:
		if left.IsNumber() {
			return left, nil
		}
	}
	return NoType, fmt.Errorf("can't %s %s values", verb, left)
}

func cellSetType(operator Operator, left, right Type) (Type, error) {
	verb, known := cellSetVerbs[operator]
	if !known {
		return NoType, fmt.Errorf("%s doesn't work on cell sets: they have + (union), & (intersection), - (difference), "+
			"^ (symmetric difference), == and in", operator)
	}
	if left.Kind != CellSetKind || right.Kind != CellSetKind {
		first, second := left, right
		if operator == Subtract {
			first, second = right, left
		}
		return NoType, fmt.Errorf("can't %s %s %s %s: %s works on two cell sets", verb, first.Describe(),
			cellSetJoiners[operator], second.Describe(), operator)
	}
	if left.Volume != right.Volume {
		first, second := left, right
		if operator == Subtract {
			first, second = right, left // "take this from that" names the right side first
		}
		return NoType, fmt.Errorf("can't %s %s %s %s: cell sets of different volumes never mix", verb,
			first.Describe(), cellSetJoiners[operator], second.Describe())
	}
	switch operator {
	case Equal, NotEqual, In:
		return BoolType, nil
	}
	return left, nil
}

// NegateType gives the type of -operand.
func NegateType(operand Type) (Type, error) {
	if operand.IsNumber() {
		return operand, nil
	}
	return NoType, fmt.Errorf("can't make %s negative: only numbers have a sign", operand.Describe())
}

// Binary works out left operator right. The types must already have been
// checked with BinaryType; the only failure left is dividing by zero.
func Binary(operator Operator, left, right Value) (Value, error) {
	switch operator {
	case Equal:
		return Bool{equal(left, right)}, nil
	case NotEqual:
		return Bool{!equal(left, right)}, nil
	}
	switch left := left.(type) {
	case Int:
		right := right.(Int)
		switch operator {
		case Add:
			return Int{new(big.Int).Add(left.number, right.number)}, nil
		case Subtract:
			return Int{new(big.Int).Sub(left.number, right.number)}, nil
		case Multiply:
			return Int{new(big.Int).Mul(left.number, right.number)}, nil
		}
		return Bool{ordered(operator, left.number.Cmp(right.number))}, nil
	case Ratio:
		right := right.(Ratio)
		switch operator {
		case Add:
			return Ratio{new(big.Rat).Add(left.fraction, right.fraction)}, nil
		case Subtract:
			return Ratio{new(big.Rat).Sub(left.fraction, right.fraction)}, nil
		case Multiply:
			return Ratio{new(big.Rat).Mul(left.fraction, right.fraction)}, nil
		case Divide:
			if right.fraction.Sign() == 0 {
				return nil, fmt.Errorf("can't divide %s by 0", left.Show())
			}
			return Ratio{new(big.Rat).Quo(left.fraction, right.fraction)}, nil
		}
		return Bool{ordered(operator, left.fraction.Cmp(right.fraction))}, nil
	case CellSet:
		right := right.(CellSet)
		switch operator {
		case Add:
			return combine(left, right, func(left, right uint64) uint64 { return left | right }), nil
		case Subtract:
			return combine(left, right, func(left, right uint64) uint64 { return left &^ right }), nil
		case Intersect:
			return combine(left, right, func(left, right uint64) uint64 { return left & right }), nil
		case Differ:
			return combine(left, right, func(left, right uint64) uint64 { return left ^ right }), nil
		case In:
			return Bool{within(left, right)}, nil
		}
	}
	panic(fmt.Sprintf("value.Binary: %s on %s was not type checked", operator, left.Type()))
}

// Negate works out -operand.
func Negate(operand Value) Value {
	switch operand := operand.(type) {
	case Int:
		return Int{new(big.Int).Neg(operand.number)}
	case Ratio:
		return Ratio{new(big.Rat).Neg(operand.fraction)}
	}
	panic(fmt.Sprintf("value.Negate: %s was not type checked", operand.Type()))
}

func equal(left, right Value) bool {
	switch left := left.(type) {
	case Int:
		return left.number.Cmp(right.(Int).number) == 0
	case Ratio:
		return left.fraction.Cmp(right.(Ratio).fraction) == 0
	case Text:
		return left.text == right.(Text).text
	case Bool:
		return left.truth == right.(Bool).truth
	case CellSet:
		return sameCells(left, right.(CellSet))
	}
	panic("value.equal: these values can't be compared")
}

func ordered(operator Operator, comparison int) bool {
	switch operator {
	case Less:
		return comparison < 0
	case LessEqual:
		return comparison <= 0
	case Greater:
		return comparison > 0
	}
	return comparison >= 0
}

// NewIntFromGo makes an Int from a Go int, such as a count of cells.
func NewIntFromGo(number int) Int { return Int{big.NewInt(int64(number))} }

// Fraction gives a ratio's exact fraction, for reading only.
func (ratio Ratio) Fraction() *big.Rat { return new(big.Rat).Set(ratio.fraction) }
