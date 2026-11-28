package value

import (
	"fmt"
	"math/big"
)

// Operator is an operator between two values, or before one.
type Operator string

const (
	Add          Operator = "+"
	Subtract     Operator = "-"
	Multiply     Operator = "*"
	Divide       Operator = "/"
	Equal        Operator = "=="
	NotEqual     Operator = "!="
	Less         Operator = "<"
	LessEqual    Operator = "<="
	Greater      Operator = ">"
	GreaterEqual Operator = ">="
)

var operatorVerbs = map[Operator]string{
	Add: "add", Subtract: "subtract", Multiply: "multiply", Divide: "divide",
	Equal: "compare", NotEqual: "compare", Less: "compare", LessEqual: "compare",
	Greater: "compare", GreaterEqual: "compare",
}

// article gives "an Int", "a Ratio".
func article(valueType Type) string {
	if valueType == IntType {
		return "an Int"
	}
	return "a " + string(valueType)
}

// BinaryType gives the type of left operator right, or explains why the two
// can't be used together. Types are never converted silently (chapter 2.6).
func BinaryType(operator Operator, left, right Type) (Type, error) {
	verb := operatorVerbs[operator]
	if left != right {
		message := fmt.Sprintf("can't %s %s and %s with %s: AMP never converts between types silently",
			verb, article(left), article(right), operator)
		if (left == IntType && right == RatioType) || (left == RatioType && right == IntType) {
			message += "; to use a whole number as a ratio, write Ratio(n, 1)"
		}
		return "", fmt.Errorf("%s", message)
	}
	switch operator {
	case Equal, NotEqual:
		return BoolType, nil
	case Less, LessEqual, Greater, GreaterEqual:
		if left == IntType || left == RatioType {
			return BoolType, nil
		}
		return "", fmt.Errorf("can't use %s on %s values: only numbers are ordered", operator, left)
	case Divide:
		switch left {
		case RatioType:
			return RatioType, nil
		case IntType:
			return "", fmt.Errorf("can't divide Ints: the answer would have to be rounded, or quietly become a Ratio; " +
				"for the exact fraction, write Ratio(top, bottom)")
		}
	case Add, Subtract, Multiply:
		if left == IntType || left == RatioType {
			return left, nil
		}
	}
	return "", fmt.Errorf("can't %s %s values", verb, left)
}

// NegateType gives the type of -operand.
func NegateType(operand Type) (Type, error) {
	if operand == IntType || operand == RatioType {
		return operand, nil
	}
	return "", fmt.Errorf("can't make %s negative: only numbers have a sign", article(operand))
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
	}
	panic("value.equal: unknown value")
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
