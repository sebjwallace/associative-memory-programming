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

// Functions maps names to the functions a program declares.
type Functions map[string]*syntax.Function

// Scope is what an expression can see: the values declared so far around it,
// the program's functions, and its constants (which are all a function's body
// can see, besides its own parameters and lets).
type Scope struct {
	Values    Values
	Functions Functions
	Constants Values
	trace     *Trace // records the run, when it is being debugged
}

var operators = map[syntax.Kind]value.Operator{
	syntax.Plus: value.Add, syntax.Minus: value.Subtract, syntax.Star: value.Multiply,
	syntax.Slash: value.Divide, syntax.Ampersand: value.Intersect, syntax.Caret: value.Differ,
	syntax.Equal: value.Equal, syntax.NotEqual: value.NotEqual, syntax.Less: value.Less,
	syntax.LessEqual: value.LessEqual, syntax.Greater: value.Greater, syntax.GreaterEqual: value.GreaterEqual,
}

// OperatorOf gives the operator on values that an operator token stands for.
func OperatorOf(token syntax.Token) value.Operator {
	if token.Kind == syntax.Keyword && token.Text == "in" {
		return value.In
	}
	return operators[token.Kind]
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
func Expr(expr syntax.Expr, scope Scope) (value.Value, *source.Problem) {
	switch expr := expr.(type) {
	case *syntax.Literal:
		literal, literalError := Literal(expr.Token)
		if literalError != nil {
			return nil, problemAt(expr, literalError.Error())
		}
		return literal, nil
	case *syntax.NameRef:
		found, known := scope.Values[expr.Name.Text]
		if !known {
			return nil, problemAt(expr, fmt.Sprintf("%s has no value yet", expr.Name.Text))
		}
		return found, nil
	case *syntax.Group:
		return Expr(expr.Inner, scope)
	case *syntax.Unary:
		operand, problem := Expr(expr.Operand, scope)
		if problem != nil {
			return nil, problem
		}
		return value.Negate(operand), nil
	case *syntax.Binary:
		left, problem := Expr(expr.Left, scope)
		if problem != nil {
			return nil, problem
		}
		right, problem := Expr(expr.Right, scope)
		if problem != nil {
			return nil, problem
		}
		result, failure := value.Binary(OperatorOf(expr.Operator), left, right)
		if failure != nil {
			return nil, problemAt(expr, failure.Error())
		}
		return result, nil
	case *syntax.Call:
		return call(expr, scope)
	case *syntax.Cells:
		return cells(expr, scope)
	case *syntax.Method:
		return method(expr, scope)
	case *syntax.Field:
		target, problem := Expr(expr.Target, scope)
		if problem != nil {
			return nil, problem
		}
		switch target := target.(type) {
		case *value.Volume:
			return value.NewIntFromGo(target.Size), nil
		case value.CellSet:
			return value.NewIntFromGo(target.Count()), nil
		}
		return nil, problemAt(expr, fmt.Sprintf("%s has no field called %s", target.Type(), expr.Name.Text))
	}
	return nil, problemAt(expr, "this expression can't be evaluated yet")
}

func cells(expr *syntax.Cells, scope Scope) (value.Value, *source.Problem) {
	volume, isVolume := scope.Values[expr.Volume.Text].(*value.Volume)
	if !isVolume {
		return nil, problemAt(expr, fmt.Sprintf("%s is not a volume", expr.Volume.Text))
	}
	indexes := make([]value.Int, 0, len(expr.Elements))
	for _, element := range expr.Elements {
		index, problem := Expr(element, scope)
		if problem != nil {
			return nil, problem
		}
		if _, outside := value.NewCellSet(volume, []value.Int{index.(value.Int)}); outside != nil {
			return nil, problemAt(element, outside.Error())
		}
		indexes = append(indexes, index.(value.Int))
	}
	picked, problem := value.NewCellSet(volume, indexes)
	if problem != nil {
		return nil, problemAt(expr, problem.Error())
	}
	return picked, nil
}

// volume makes Volume(size: ..., density: low to high), or with a shape in
// place of the size, or with one density.
func volume(expr *syntax.Call, scope Scope) (value.Value, *source.Problem) {
	var shape []value.Int
	var size value.Value
	if list, isShape := expr.Arguments[0].Value.(*syntax.List); isShape {
		for _, element := range list.Elements {
			along, problem := Expr(element, scope)
			if problem != nil {
				return nil, problem
			}
			shape = append(shape, along.(value.Int))
		}
	} else {
		worked, problem := Expr(expr.Arguments[0].Value, scope)
		if problem != nil {
			return nil, problem
		}
		size = worked
	}
	density := expr.Arguments[1].Value
	low, high := density, density
	if spread, isRange := density.(*syntax.Range); isRange {
		low, high = spread.Low, spread.High
	}
	lowest, problem := Expr(low, scope)
	if problem != nil {
		return nil, problem
	}
	highest, problem := Expr(high, scope)
	if problem != nil {
		return nil, problem
	}
	var made *value.Volume
	var failure error
	if shape != nil {
		made, failure = value.NewShapedVolume(shape, lowest.(value.Ratio), highest.(value.Ratio))
	} else {
		made, failure = value.NewVolume(size.(value.Int), lowest.(value.Ratio), highest.(value.Ratio))
	}
	if failure != nil {
		return nil, problemAt(expr, failure.Error())
	}
	return made, nil
}

// method works out a method call: so far, table.at(3, 2).
func method(expr *syntax.Method, scope Scope) (value.Value, *source.Problem) {
	target, problem := Expr(expr.Target, scope)
	if problem != nil {
		return nil, problem
	}
	volume := target.(*value.Volume)
	var coordinates []value.Int
	for _, argument := range expr.Arguments {
		coordinate, problem := Expr(argument.Value, scope)
		if problem != nil {
			return nil, problem
		}
		coordinates = append(coordinates, coordinate.(value.Int))
	}
	cell, failure := volume.At(coordinates)
	if failure != nil {
		return nil, problemAt(expr, failure.Error())
	}
	return cell, nil
}

func call(expr *syntax.Call, scope Scope) (value.Value, *source.Problem) {
	if expr.Callee.Text == "Volume" {
		return volume(expr, scope)
	}
	var arguments []value.Value
	for _, argument := range expr.Arguments {
		argumentValue, problem := Expr(argument.Value, scope)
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
	function, known := scope.Functions[expr.Callee.Text]
	if !known {
		return nil, problemAt(expr, fmt.Sprintf("%s can't be called yet", expr.Callee.Text))
	}
	return callFunction(function, expr.Start().Line, arguments, scope)
}

// callFunction runs a function with the values it is given. Its body sees
// only its parameters, its own lets and the program's constants. If it fails,
// its frame stays in the trace, so the debugger shows where it was.
func callFunction(function *syntax.Function, callLine int, arguments []value.Value, outer Scope) (value.Value, *source.Problem) {
	inner := Scope{Values: Values{}, Functions: outer.Functions, Constants: outer.Constants, trace: outer.trace}
	for name, constant := range outer.Constants {
		inner.Values[name] = constant
	}
	for index, parameter := range function.Parameters {
		inner.Values[parameter.Name.Text] = arguments[index]
	}
	inner.trace.entered(function, callLine, arguments)
	for _, declaration := range function.Body {
		worked, problem := Expr(declaration.Value, inner)
		if problem != nil {
			return nil, problem
		}
		inner.Values[declaration.Name.Text] = bind(declaration, worked)
		inner.trace.bound(declaration, worked)
	}
	result, problem := Expr(function.Result, inner)
	if problem != nil {
		return nil, problem
	}
	inner.trace.returned(function, result)
	return result, nil
}

// bind gives a value to a declaration's name. A new volume takes the name of
// the let that holds it: the name its cell sets are shown with. A volume made
// inside a function and returned takes the name it is given by the caller.
func bind(declaration *syntax.Declaration, bound value.Value) value.Value {
	if volume, isVolume := bound.(*value.Volume); isVolume {
		volume.Name = declaration.Name.Text
	}
	return bound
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
func Run(declarations []Binding, functions Functions) ([]Binding, *source.Problem) {
	return run(declarations, functions, nil)
}

func run(declarations []Binding, functions Functions, trace *Trace) ([]Binding, *source.Problem) {
	constants := Values{}
	for _, binding := range declarations {
		if binding.Declaration.IsConst() {
			constants[binding.Declaration.Name.Text] = binding.Value
		}
	}
	scope := Scope{Values: Values{}, Functions: functions, Constants: constants, trace: trace}
	var results []Binding
	for _, binding := range declarations {
		if binding.Value == nil {
			worked, problem := Expr(binding.Declaration.Value, scope)
			if problem != nil {
				return results, problem
			}
			binding.Value = bind(binding.Declaration, worked)
			trace.bound(binding.Declaration, binding.Value)
		}
		scope.Values[binding.Declaration.Name.Text] = binding.Value
		results = append(results, binding)
	}
	return results, nil
}
