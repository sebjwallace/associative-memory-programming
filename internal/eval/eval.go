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
	// The function being run, and the line it was called from, so that what it
	// writes records which function wrote it.
	function string
	callLine int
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
	case *syntax.Index:
		return index(expr, scope)
	case *syntax.Write:
		return write(expr, scope)
	case *syntax.Field:
		target, problem := Expr(expr.Target, scope)
		if problem != nil {
			return nil, problem
		}
		switch target := target.(type) {
		case *value.Space:
			if expr.Name.Text == "capacity" {
				return value.NewIntFromGo(target.Capacity), nil
			}
			return value.NewIntFromGo(target.CellCount()), nil
		case *value.Volume:
			return value.NewIntFromGo(target.Size), nil
		case value.CellSet:
			return value.NewIntFromGo(target.Count()), nil
		case *value.Palette:
			return value.NewIntFromGo(target.Size()), nil
		case value.List:
			return value.NewIntFromGo(len(target.Items)), nil
		case value.Encoding:
			if expr.Name.Text == "source" {
				return target.Source, nil
			}
			return value.NewText(target.Label), nil
		case *value.Encoder:
			return value.NewIntFromGo(target.Width()), nil
		case value.Result:
			return resultField(target, expr.Name.Text), nil
		case value.Heat:
			switch expr.Name.Text {
			case "cells":
				return target.Cells(), nil
			case "unexplained":
				return target.Unexplained, nil
			case "contested":
				return target.Contested, nil
			case "total":
				return value.NewIntFromGo(target.Total()), nil
			}
			proportion, _ := value.NewRatio(value.NewIntFromGo(target.Total()), value.NewIntFromGo(target.Volume().Size))
			return proportion, nil
		case *value.Assembly:
			switch expr.Name.Text {
			case "cells":
				return target.Cells, nil
			case "fixed":
				return value.NewBool(target.Fixed), nil
			case "source":
				return target.Source, nil
			}
			return value.NewIntFromGo(target.Cells.Count()), nil
		}
		return nil, problemAt(expr, fmt.Sprintf("%s has no field called %s", target.Type(), expr.Name.Text))
	}
	return nil, problemAt(expr, "this expression can't be evaluated yet")
}

// cells works out braces after a name: cells picked from a volume or space,
// by index or by encoding, or the encoding an encoder gives a label.
func cells(expr *syntax.Cells, scope Scope) (value.Value, *source.Problem) {
	if encoder, isEncoder := scope.Values[expr.Volume.Text].(*value.Encoder); isEncoder {
		label, problem := Expr(expr.Elements[0], scope)
		if problem != nil {
			return nil, problem
		}
		encoding, failure := encoder.Label(label.(value.Text).String(), sourceOf(expr))
		if failure != nil {
			return nil, problemAt(expr.Elements[0], failure.Error())
		}
		return encoding, nil
	}
	holder, holds := scope.Values[expr.Volume.Text].(value.Holder)
	if !holds {
		return nil, problemAt(expr, fmt.Sprintf("%s is not a volume or space", expr.Volume.Text))
	}
	var indexes []value.Int
	var encodings []value.Encoding
	for _, element := range expr.Elements {
		worked, problem := Expr(element, scope)
		if problem != nil {
			return nil, problem
		}
		switch worked := worked.(type) {
		case value.Int:
			if _, outside := value.NewCellSet(holder, []value.Int{worked}); outside != nil {
				return nil, problemAt(element, outside.Error())
			}
			indexes = append(indexes, worked)
		case value.Encoding:
			encodings = append(encodings, worked)
		case value.List:
			for _, item := range worked.Items {
				encodings = append(encodings, item.(value.Encoding))
			}
		}
		if _, failure := value.FromEncodings(holder, encodings); failure != nil {
			return nil, problemAt(element, failure.Error())
		}
	}
	picked, failure := value.NewCellSet(holder, indexes)
	if failure != nil {
		return nil, problemAt(expr, failure.Error())
	}
	fromEncodings, _ := value.FromEncodings(holder, encodings)
	combined, _ := value.Binary(value.Add, picked, fromEncodings)
	return combined, nil
}

// sourceOf gives the source of input encoded at an expression in the program.
func sourceOf(expr syntax.Expr) value.Source {
	return value.Source{Line: expr.Start().Line, Col: expr.Start().Col}
}

// volume makes Volume(size: ..., density: low to high), or with one density.
func volume(expr *syntax.Call, scope Scope) (value.Value, *source.Problem) {
	size, problem := Expr(expr.Arguments[0].Value, scope)
	if problem != nil {
		return nil, problem
	}
	lowest, highest, problem := density(expr.Arguments[1].Value, scope)
	if problem != nil {
		return nil, problem
	}
	made, failure := value.NewVolume(size.(value.Int), lowest.(value.Ratio), highest.(value.Ratio))
	if failure != nil {
		return nil, problemAt(expr, failure.Error())
	}
	return made, nil
}

// space makes Space(shape: [...], capacity: ... or palette: ..., density: ...).
func space(expr *syntax.Call, scope Scope) (value.Value, *source.Problem) {
	var shape []value.Int
	for _, element := range expr.Arguments[0].Value.(*syntax.List).Elements {
		along, problem := Expr(element, scope)
		if problem != nil {
			return nil, problem
		}
		shape = append(shape, along.(value.Int))
	}
	holds, problem := Expr(expr.Arguments[1].Value, scope)
	if problem != nil {
		return nil, problem
	}
	capacity, palette := value.NewIntFromGo(0), (*value.Palette)(nil)
	if expr.Arguments[1].Label.Text == "palette" {
		palette = holds.(*value.Palette)
	} else {
		capacity = holds.(value.Int)
	}
	lowest, highest, problem := density(expr.Arguments[2].Value, scope)
	if problem != nil {
		return nil, problem
	}
	made, failure := value.NewSpace(shape, capacity, palette, lowest.(value.Int), highest.(value.Int))
	if failure != nil {
		return nil, problemAt(expr, failure.Error())
	}
	return made, nil
}

// density works out the ends of a density: low to high, or one value for both.
func density(spread syntax.Expr, scope Scope) (value.Value, value.Value, *source.Problem) {
	low, high := spread, spread
	if ends, isRange := spread.(*syntax.Range); isRange {
		low, high = ends.Low, ends.High
	}
	lowest, problem := Expr(low, scope)
	if problem != nil {
		return nil, nil, problem
	}
	highest, problem := Expr(high, scope)
	if problem != nil {
		return nil, nil, problem
	}
	return lowest, highest, nil
}

// method works out a method call: space.at(x, y), space.of(value) and
// space.lay(encodings, x, y), and encoder.encode(text).
func method(expr *syntax.Method, scope Scope) (value.Value, *source.Problem) {
	target, problem := Expr(expr.Target, scope)
	if problem != nil {
		return nil, problem
	}
	var arguments []value.Value
	for _, argument := range expr.Arguments {
		worked, problem := Expr(argument.Value, scope)
		if problem != nil {
			return nil, problem
		}
		arguments = append(arguments, worked)
	}
	if heat, isHeat := target.(value.Heat); isHeat {
		return value.NewIntFromGo(heat.At(arguments[0].(value.CellSet))), nil
	}
	if encoder, isEncoder := target.(*value.Encoder); isEncoder {
		encodings, failure := encoder.Encode(arguments[0].(value.Text).String(), sourceOf(expr))
		if failure != nil {
			return nil, problemAt(expr.Arguments[0].Value, failure.Error())
		}
		return encodings, nil
	}
	space := target.(*value.Space)
	coordinatesFrom := func(values []value.Value) []value.Int {
		var coordinates []value.Int
		for _, coordinate := range values {
			coordinates = append(coordinates, coordinate.(value.Int))
		}
		return coordinates
	}
	var cells value.CellSet
	var failure error
	switch expr.Name.Text {
	case "at":
		cells, failure = space.At(coordinatesFrom(arguments))
	case "lay":
		cells, failure = space.Lay(arguments[0].(value.List), coordinatesFrom(arguments[1:]))
	default:
		switch chosen := arguments[0].(type) {
		case value.Int:
			position, small := chosen.Small()
			if !small {
				position = 0
			}
			cells, failure = space.Of(position)
		case value.Text:
			cells, failure = space.OfEntry(chosen.String())
		}
	}
	if failure != nil {
		return nil, problemAt(expr, failure.Error())
	}
	return cells, nil
}

// index works out apple_line[1]: one item of a list.
func index(expr *syntax.Index, scope Scope) (value.Value, *source.Problem) {
	list, problem := Expr(expr.Target, scope)
	if problem != nil {
		return nil, problem
	}
	position, problem := Expr(expr.Position, scope)
	if problem != nil {
		return nil, problem
	}
	item, failure := list.(value.List).At(position.(value.Int))
	if failure != nil {
		return nil, problemAt(expr.Position, failure.Error())
	}
	return item, nil
}

func call(expr *syntax.Call, scope Scope) (value.Value, *source.Problem) {
	switch expr.Callee.Text {
	case "Volume":
		return volume(expr, scope)
	case "Space":
		return space(expr, scope)
	}
	var arguments []value.Value
	for _, argument := range expr.Arguments {
		argumentValue, problem := Expr(argument.Value, scope)
		if problem != nil {
			return nil, problem
		}
		arguments = append(arguments, argumentValue)
	}
	switch expr.Callee.Text {
	case "complete":
		result := arguments[0].(*value.Volume).Complete(arguments[1].(value.CellSet))
		scope.trace.completed(result, expr.Start().Line)
		return result, nil
	case "touch":
		return arguments[0].(*value.Volume).Touch(arguments[1].(value.CellSet)), nil
	case "Ratio":
		ratio, failure := value.NewRatio(arguments[0].(value.Int), arguments[1].(value.Int))
		if failure != nil {
			return nil, problemAt(expr, failure.Error())
		}
		return ratio, nil
	case "Palette":
		palette, failure := value.NewPalette(arguments[0].(value.Text).String())
		if failure != nil {
			return nil, problemAt(expr, failure.Error())
		}
		return palette, nil
	case "Encoder":
		encoder, failure := value.NewEncoder(arguments[0].(value.Text).String(), arguments[1].(value.Int),
			arguments[2].(value.Text).String())
		if failure != nil {
			return nil, problemAt(expr, failure.Error())
		}
		return encoder, nil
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
	inner := Scope{Values: Values{}, Functions: outer.Functions, Constants: outer.Constants, trace: outer.trace,
		function: function.Name.Text, callLine: callLine}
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

// bind gives a value to a declaration's name. A new volume or space takes the
// name of the let that holds it: the name its cell sets are shown with. One
// made inside a function and returned takes the name given by the caller.
func bind(declaration *syntax.Declaration, bound value.Value) value.Value {
	switch holder := bound.(type) {
	case *value.Volume:
		holder.Name = declaration.Name.Text
	case *value.Space:
		holder.Name = declaration.Name.Text
	case *value.Assembly:
		if holder.Name == "" {
			holder.Name = declaration.Name.Text // the first let to hold an assembly names it
		}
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
	return runWith(declarations, functions, trace, nil)
}

// runWith runs the program, calling between each time one more declaration
// has its value (with how many have, and the scope as it stands), so that
// tests can run in their places.
func runWith(declarations []Binding, functions Functions, trace *Trace, between func(done int, scope Scope)) ([]Binding, *source.Problem) {
	constants := Values{}
	for _, binding := range declarations {
		if binding.Declaration.IsConst() {
			constants[binding.Declaration.Name.Text] = binding.Value
		}
	}
	scope := Scope{Values: Values{}, Functions: functions, Constants: constants, trace: trace}
	var results []Binding
	if between != nil {
		between(0, scope)
	}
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
		if between != nil {
			between(len(results), scope)
		}
	}
	return results, nil
}

// write puts structure into a volume and gives the new assembly. What it binds
// is every cell of every label, encoding and cell set between the brackets.
func write(expr *syntax.Write, scope Scope) (value.Value, *source.Problem) {
	volume := scope.Values[expr.Volume.Text].(*value.Volume)
	var encoder *value.Encoder
	if expr.Using != nil {
		encoder = scope.Values[expr.Using.Text].(*value.Encoder)
	}
	cells, _ := value.FromEncodings(volume, nil)
	for _, element := range expr.Elements {
		var bound value.Value
		if literal, isLabel := element.(*syntax.Literal); isLabel && literal.Token.Kind == syntax.TextLit {
			encoding, failure := encoder.Label(literal.Token.Text[1:len(literal.Token.Text)-1], sourceOf(element))
			if failure != nil {
				return nil, problemAt(element, failure.Error())
			}
			bound = encoding
		} else {
			worked, problem := Expr(element, scope)
			if problem != nil {
				return nil, problem
			}
			bound = worked
		}
		if picked, isCells := bound.(value.CellSet); isCells {
			joined, _ := value.Binary(value.Add, cells, picked)
			cells = joined.(value.CellSet)
			continue
		}
		var encodings []value.Encoding
		switch bound := bound.(type) {
		case value.Encoding:
			encodings = []value.Encoding{bound}
		case value.List:
			for _, item := range bound.Items {
				encodings = append(encodings, item.(value.Encoding))
			}
		}
		encoded, failure := value.FromEncodings(volume, encodings)
		if failure != nil {
			return nil, problemAt(element, failure.Error())
		}
		joined, _ := value.Binary(value.Add, cells, encoded)
		cells = joined.(value.CellSet)
	}
	source := value.Source{Line: expr.Start().Line, Col: expr.Start().Col, Written: true, Function: scope.function,
		CallLine: scope.callLine}
	assembly, failure := volume.Write(cells, expr.Fixed != nil, source)
	if failure != nil {
		return nil, problemAt(expr, failure.Error())
	}
	return assembly, nil
}

// resultField gives a field of a result.
func resultField(result value.Result, name string) value.Value {
	assemblies := func(found []*value.Assembly) value.List {
		list := value.List{Of: value.AssemblyType(result.Volume.Name)}
		for _, assembly := range found {
			list.Items = append(list.Items, assembly)
		}
		return list
	}
	switch name {
	case "cells":
		return result.Cells()
	case "cue":
		return result.Cue
	case "candidates":
		var completed []*value.Assembly
		for _, candidate := range result.Completed {
			completed = append(completed, candidate.Assembly)
		}
		return assemblies(completed)
	case "ties":
		return assemblies(result.Tied())
	case "settled":
		return value.NewBool(result.Settled())
	case "heat":
		return result.Heat
	}
	return value.NewIntFromGo(result.Version)
}
