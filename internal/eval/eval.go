// Package eval works out the values of AMP expressions and runs programs. It
// works on programs the checker has accepted, so every type is already right;
// what can still fail while running is explained as a problem.
package eval

import (
	"fmt"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// Values maps names to the values declared so far.
type Values map[string]value.Value

// Operators maps operator tokens to the operators on values.
var Operators = map[syntax.Kind]value.Operator{
	syntax.Plus: value.Add, syntax.Minus: value.Subtract, syntax.Star: value.Multiply,
	syntax.Slash: value.Divide, syntax.Equal: value.Equal, syntax.NotEqual: value.NotEqual,
	syntax.Less: value.Less, syntax.LessEqual: value.LessEqual, syntax.Greater: value.Greater,
	syntax.GreaterEqual: value.GreaterEqual,
}

// Literal gives the value of a literal token.
func Literal(token syntax.Token) (value.Value, error) {
	switch token.Kind {
	case syntax.IntLit:
		if whole, ok := value.NewInt(token.Text); ok {
			return whole, nil
		}
	case syntax.RatioLit:
		if ratio, ok := value.NewPercent(token.Text[:len(token.Text)-1]); ok {
			return ratio, nil
		}
	case syntax.TextLit:
		return value.NewText(token.Text[1 : len(token.Text)-1]), nil
	case syntax.BoolLit:
		return value.NewBool(token.Text == "true"), nil
	}
	return nil, fmt.Errorf("%q is not a literal value", token.Text)
}

// Expr works out the value of an expression from the values declared so far.
func Expr(expr syntax.Expr, values Values) (value.Value, *source.Problem) {
	switch expr := expr.(type) {
	case *syntax.Literal:
		literal, literalError := Literal(expr.Token)
		if literalError != nil {
			return nil, problemAt(expr, literalError.Error())
		}
		return literal, nil
	case *syntax.NameRef:
		found, known := values[expr.Name.Text]
		if !known {
			return nil, problemAt(expr, fmt.Sprintf("%s has no value yet", expr.Name.Text))
		}
		return found, nil
	case *syntax.Group:
		return Expr(expr.Inner, values)
	case *syntax.Unary:
		operand, problem := Expr(expr.Operand, values)
		if problem != nil {
			return nil, problem
		}
		return value.Negate(operand), nil
	case *syntax.Binary:
		left, problem := Expr(expr.Left, values)
		if problem != nil {
			return nil, problem
		}
		right, problem := Expr(expr.Right, values)
		if problem != nil {
			return nil, problem
		}
		result, failure := value.Binary(Operators[expr.Operator.Kind], left, right)
		if failure != nil {
			return nil, problemAt(expr, failure.Error())
		}
		return result, nil
	case *syntax.Call:
		return call(expr, values)
	}
	return nil, problemAt(expr, "this expression can't be evaluated yet")
}

func call(expr *syntax.Call, values Values) (value.Value, *source.Problem) {
	var arguments []value.Value
	for _, argument := range expr.Arguments {
		argumentValue, problem := Expr(argument.Value, values)
		if problem != nil {
			return nil, problem
		}
		arguments = append(arguments, argumentValue)
	}
	if expr.Callee.Text == "Ratio" {
		ratio, failure := value.NewRatio(arguments[0].(value.Int), arguments[1].(value.Int))
		if failure != nil {
			return nil, problemAt(expr, failure.Error())
		}
		return ratio, nil
	}
	return nil, problemAt(expr, fmt.Sprintf("%s can't be called yet", expr.Callee.Text))
}

func problemAt(expr syntax.Expr, message string) *source.Problem {
	return &source.Problem{Stage: source.Evaluating, Start: expr.Start(), End: expr.End(), Message: message}
}

// Binding is a name and the value it was given.
type Binding struct {
	Declaration *syntax.Declaration
	Type        value.Type
	Value       value.Value
}

// Run works out every declaration in order. A const already has its value; a
// let is worked out now. If one fails, running stops there, because what
// follows may depend on it, and the problem says why.
func Run(declarations []Binding) ([]Binding, *source.Problem) {
	values := Values{}
	var results []Binding
	for _, binding := range declarations {
		if binding.Value == nil {
			worked, problem := Expr(binding.Declaration.Value, values)
			if problem != nil {
				return results, problem
			}
			binding.Value = worked
		}
		values[binding.Declaration.Name.Text] = binding.Value
		results = append(results, binding)
	}
	return results, nil
}
