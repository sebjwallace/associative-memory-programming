// Package check checks a program before it runs (chapter 3): every name is
// declared before it is used, every value has the type written next to it,
// types are never mixed, and every call matches the function it calls.
// Constants are worked out here too, because a const is known before the
// program runs (chapter 4.3).
package check

import (
	"fmt"
	"strings"

	"github.com/sebjwallace/associative-memory-programming/internal/eval"
	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// Program is a checked program, ready to run.
type Program struct {
	Declarations []Declaration
	Functions    eval.Functions
}

// Declaration is a checked declaration: its type, and for a const its value.
type Declaration struct {
	Syntax *syntax.Declaration
	Type   value.Type
	Value  value.Value // known before running for a const; nil for a let
}

// ordinaryTypes are the types built so far.
var ordinaryTypes = map[string]value.Type{
	"Int": value.IntType, "Ratio": value.RatioType, "Text": value.TextType, "Bool": value.BoolType,
}

// laterTypes are AMP's types that are specified but not built yet.
var laterTypes = map[string]string{
	"List": "lists", "Volume": "volumes", "CellSet": "cell sets", "Encoder": "encoders",
	"Encoding": "encodings", "Assembly": "assemblies", "Result": "results", "Heat": "heat",
	"HeatModel": "heat models", "Source": "sources",
}

// signature is what a call needs to know about a function.
type signature struct {
	function   *syntax.Function
	parameters []value.Type // an empty type marks a parameter with a problem
	result     value.Type   // empty when the return type has a problem
}

// named is a name visible in a scope, and where it was declared.
type named struct {
	token     syntax.Token
	isConst   bool
	valueType value.Type // empty when its declaration had a problem
	what      string     // "a let", "a const", "a parameter"
}

// scope is where an expression is checked: the top of the file, or a
// function's body.
type scope struct {
	function *syntax.Function // nil at the top of the file
	// everywhere holds every name declared in the scope, so a name used too
	// early can be told apart from a name that doesn't exist.
	everywhere map[string]syntax.Token
	visible    map[string]named
	current    *syntax.Declaration // the declaration being checked, if any
}

type checker struct {
	problems  []source.Problem
	functions map[string]*signature
	top       *scope
	constants eval.Values
	calls     map[string][]syntax.Token // the functions each function calls
}

// Check checks a parsed file.
func Check(file *syntax.File) (*Program, []source.Problem) {
	checker := &checker{
		functions: map[string]*signature{},
		top:       &scope{everywhere: map[string]syntax.Token{}, visible: map[string]named{}},
		constants: eval.Values{},
		calls:     map[string][]syntax.Token{},
	}
	program := &Program{Functions: eval.Functions{}}

	// Functions can be called from anywhere in the file, so their signatures
	// are read first.
	for _, function := range file.Functions {
		checker.signature(function)
	}
	for _, declaration := range file.Declarations {
		name := declaration.Name.Text
		if _, taken := checker.top.everywhere[name]; !taken {
			checker.top.everywhere[name] = declaration.Name
		}
	}
	for _, declaration := range file.Declarations {
		if checked, ok := checker.topDeclaration(declaration); ok {
			program.Declarations = append(program.Declarations, checked)
		}
	}
	for _, function := range file.Functions {
		if checker.functions[function.Name.Text].function == function && checker.body(function) {
			program.Functions[function.Name.Text] = function
		}
	}
	checker.findRepetition(file.Functions)
	return program, source.InOrder(checker.problems)
}

// Source lexes, parses and checks source text, with every problem found.
func Source(text string) (*Program, []source.Problem) {
	file, problems := syntax.LexAndParse(text)
	program, checkProblems := Check(file)
	return program, source.InOrder(append(problems, checkProblems...))
}

// Run runs a checked program, giving every name its value in order.
func (program *Program) Run() ([]eval.Binding, *source.Problem) {
	var declarations []eval.Binding
	for _, declaration := range program.Declarations {
		declarations = append(declarations, eval.Binding{
			Declaration: declaration.Syntax, Type: declaration.Type, Value: declaration.Value,
		})
	}
	return eval.Run(declarations, program.Functions)
}

func (checker *checker) report(start, end source.Pos, format string, arguments ...any) {
	checker.problems = append(checker.problems, source.Problem{
		Stage: source.Checking, Start: start, End: end, Message: fmt.Sprintf(format, arguments...),
	})
}

func (checker *checker) signature(function *syntax.Function) {
	name := function.Name
	if earlier, taken := checker.functions[name.Text]; taken {
		checker.report(name.Start, name.End, "a function called %s is already declared on line %d",
			name.Text, earlier.function.Name.Start.Line)
		return
	}
	found := &signature{function: function}
	seen := map[string]bool{}
	for _, parameter := range function.Parameters {
		parameterType, ok := checker.typeExpr(parameter.Type)
		if parameter.Mut != nil {
			checker.report(parameter.Mut.Start, parameter.Mut.End, "mut marks a volume that a function changes, "+
				"and volumes aren't built yet: Int, Ratio, Text and Bool values never change")
			ok = false
		}
		if seen[parameter.Name.Text] {
			checker.report(parameter.Name.Start, parameter.Name.End, "%s has two parameters called %s", name.Text, parameter.Name.Text)
			ok = false
		}
		seen[parameter.Name.Text] = true
		if !ok {
			parameterType = ""
		}
		found.parameters = append(found.parameters, parameterType)
	}
	if result, ok := checker.typeExpr(function.ReturnType); ok {
		found.result = result
	}
	checker.functions[name.Text] = found
}

func (checker *checker) topDeclaration(declaration *syntax.Declaration) (Declaration, bool) {
	name := declaration.Name
	if function, isFunction := checker.functions[name.Text]; isFunction {
		checker.report(name.Start, name.End, "%s is already the name of a function, on line %d: a name always means one thing",
			name.Text, function.function.Name.Start.Line)
		return Declaration{}, false
	}
	valueType, ok := checker.declaration(declaration, checker.top)
	if !ok {
		return Declaration{}, false
	}
	checked := Declaration{Syntax: declaration, Type: valueType}
	if declaration.IsConst() {
		constant, problem := eval.Expr(declaration.Value, eval.Scope{Values: checker.constants})
		if problem != nil {
			problem.Message += " (found before running, because " + name.Text + " is a const)"
			checker.problems = append(checker.problems, *problem)
			checker.top.visible[name.Text] = named{token: name, isConst: true, what: "a const"}
			return Declaration{}, false
		}
		checked.Value = constant
		checker.constants[name.Text] = constant
	}
	return checked, true
}

// declaration checks a let or const in a scope, and makes its name visible
// there. It gives the declaration's type.
func (checker *checker) declaration(declaration *syntax.Declaration, in *scope) (value.Type, bool) {
	name := declaration.Name
	if earlier, taken := in.visible[name.Text]; taken {
		checker.report(name.Start, name.End, "%s is already declared on line %d, as %s: a name always means one value, "+
			"so it can't be declared again", name.Text, earlier.token.Start.Line, earlier.what)
		return "", false
	}
	what := "a let"
	if declaration.IsConst() {
		what = "a const"
	}

	in.current = declaration
	declaredType, typeOK := checker.typeExpr(declaration.Type)
	valueType, valueOK := checker.expr(declaration.Value, in)
	in.current = nil
	ok := typeOK && valueOK
	if ok && valueType != declaredType {
		checker.report(declaration.Value.Start(), declaration.Value.End(),
			"%s is declared as %s, but its value is %s", name.Text, declaredType, article(valueType))
		ok = false
	}
	entry := named{token: name, isConst: declaration.IsConst(), what: what}
	if ok {
		entry.valueType = declaredType
	}
	in.visible[name.Text] = entry
	return declaredType, ok
}

// body checks a function's body: its lets, then the value it returns.
func (checker *checker) body(function *syntax.Function) bool {
	found := checker.functions[function.Name.Text]
	in := &scope{function: function, everywhere: map[string]syntax.Token{}, visible: map[string]named{}}
	for name, entry := range checker.top.visible {
		if entry.isConst {
			in.visible[name] = entry
		}
	}
	ok := true
	for index, parameter := range function.Parameters {
		if existing, taken := in.visible[parameter.Name.Text]; taken {
			if !existing.isConst {
				continue // a repeated parameter, already reported with the signature
			}
			checker.report(parameter.Name.Start, parameter.Name.End, "%s is already the name of a const, on line %d: "+
				"a name always means one value, so give the parameter its own name", parameter.Name.Text, existing.token.Start.Line)
			ok = false
			continue
		}
		in.visible[parameter.Name.Text] = named{token: parameter.Name, valueType: found.parameters[index], what: "a parameter"}
	}
	for _, declaration := range function.Body {
		if _, taken := in.everywhere[declaration.Name.Text]; !taken {
			in.everywhere[declaration.Name.Text] = declaration.Name
		}
	}
	for _, declaration := range function.Body {
		if _, declarationOK := checker.declaration(declaration, in); !declarationOK {
			ok = false
		}
	}

	resultType, resultOK := checker.expr(function.Result, in)
	if resultOK && found.result != "" && resultType != found.result {
		checker.report(function.Result.Start(), function.Result.End(), "%s returns %s, but this is %s",
			function.Name.Text, article(found.result), article(resultType))
		resultOK = false
	}
	for _, parameterType := range found.parameters {
		ok = ok && parameterType != ""
	}
	return ok && resultOK && found.result != ""
}

func (checker *checker) typeExpr(typeExpr *syntax.TypeExpr) (value.Type, bool) {
	name := typeExpr.Name
	if ordinary, known := ordinaryTypes[name.Text]; known {
		if len(typeExpr.Parameters) > 0 {
			checker.report(typeExpr.Start(), typeExpr.End(), "%s has no parameters: write just %s", name.Text, name.Text)
			return "", false
		}
		return ordinary, true
	}
	if what, later := laterTypes[name.Text]; later {
		checker.report(name.Start, name.End, "%s is part of AMP, but %s aren't built yet: so far values are Int, Ratio, Text or Bool",
			name.Text, what)
		return "", false
	}
	checker.report(name.Start, name.End, "there is no type called %s: so far values are Int, Ratio, Text or Bool", name.Text)
	return "", false
}

// expr gives the type of an expression, reporting what is wrong with it.
func (checker *checker) expr(expr syntax.Expr, in *scope) (value.Type, bool) {
	switch expr := expr.(type) {
	case *syntax.Literal:
		literal, literalError := eval.Literal(expr.Token)
		if literalError != nil {
			checker.report(expr.Start(), expr.End(), "%s", literalError.Error())
			return "", false
		}
		return literal.Type(), true
	case *syntax.NameRef:
		return checker.name(expr.Name, in)
	case *syntax.Group:
		return checker.expr(expr.Inner, in)
	case *syntax.Unary:
		operand, ok := checker.expr(expr.Operand, in)
		if !ok {
			return "", false
		}
		negated, failure := value.NegateType(operand)
		if failure != nil {
			checker.report(expr.Start(), expr.End(), "%s", failure.Error())
			return "", false
		}
		return negated, true
	case *syntax.Binary:
		left, leftOK := checker.expr(expr.Left, in)
		right, rightOK := checker.expr(expr.Right, in)
		if !leftOK || !rightOK {
			return "", false
		}
		result, failure := value.BinaryType(eval.Operators[expr.Operator.Kind], left, right)
		if failure != nil {
			checker.report(expr.Start(), expr.End(), "%s", failure.Error())
			return "", false
		}
		return result, true
	case *syntax.Call:
		return checker.call(expr, in)
	}
	checker.report(expr.Start(), expr.End(), "this expression can't be checked yet")
	return "", false
}

func (checker *checker) name(name syntax.Token, in *scope) (value.Type, bool) {
	found, visible := in.visible[name.Text]
	inConst := in.current != nil && in.current.IsConst()
	switch {
	case !visible && in.current != nil && name.Text == in.current.Name.Text:
		checker.report(name.Start, name.End, "%s is used in its own declaration, before it has a value", name.Text)
		return "", false
	case !visible && in.everywhere[name.Text].Text != "":
		checker.report(name.Start, name.End, "%s is used before it is declared, on line %d: declare it first",
			name.Text, in.everywhere[name.Text].Start.Line)
		return "", false
	case !visible && in.function != nil && checker.top.everywhere[name.Text].Text != "":
		checker.report(name.Start, name.End, "%s can only use its parameters, its own lets and constants, but %s is a let "+
			"at the top of the file: pass it in as a parameter", in.function.Name.Text, name.Text)
		return "", false
	case !visible && checker.functions[name.Text] != nil:
		checker.report(name.Start, name.End, "%s is a function: to use it, call it, as in %s(...)", name.Text, name.Text)
		return "", false
	case !visible:
		checker.report(name.Start, name.End, "nothing called %s has been declared", name.Text)
		return "", false
	case found.valueType == "":
		return "", false // its own declaration had a problem, already reported
	case inConst && !found.isConst:
		checker.report(name.Start, name.End, "%s is a const, so it can only use other consts, but %s is %s "+
			"(its value is only known once the program runs)", in.current.Name.Text, name.Text, found.what)
		return "", false
	}
	return found.valueType, true
}

func (checker *checker) call(call *syntax.Call, in *scope) (value.Type, bool) {
	callee := call.Callee
	if callee.Text == "Ratio" {
		return checker.ratio(call, in)
	}
	found, known := checker.functions[callee.Text]
	switch {
	case !known && laterTypes[callee.Text] != "":
		checker.report(callee.Start, callee.End, "%s is part of AMP, but %s aren't built yet", callee.Text, laterTypes[callee.Text])
		return "", false
	case !known && callee.Kind == syntax.TypeName:
		checker.report(callee.Start, callee.End, "there is no type called %s to make: so far the only one is Ratio(top, bottom)", callee.Text)
		return "", false
	case !known:
		checker.report(callee.Start, callee.End, "there is no function called %s", callee.Text)
		return "", false
	}
	if in.function != nil {
		checker.calls[in.function.Name.Text] = append(checker.calls[in.function.Name.Text], callee)
	}

	ok := true
	if in.current != nil && in.current.IsConst() {
		checker.report(callee.Start, callee.End, "%s is a const, and consts can't call functions yet: "+
			"use let, or work the value out from other consts", in.current.Name.Text)
		ok = false
	}
	parameters := found.function.Parameters
	if len(call.Arguments) != len(parameters) {
		checker.report(call.Start(), call.End(), "%s takes %s, but this call gives %d", callee.Text,
			describeParameters(found), len(call.Arguments))
		ok = false
	}
	for index, argument := range call.Arguments {
		if argument.Label != nil {
			checker.report(argument.Label.Start, argument.Label.End, "values are passed to %s in order, without labels", callee.Text)
			ok = false
		}
		argumentType, argumentOK := checker.expr(argument.Value, in)
		if argumentOK && index < len(parameters) && found.parameters[index] != "" && argumentType != found.parameters[index] {
			checker.report(argument.Value.Start(), argument.Value.End(), "%s's parameter %s is %s, but this is %s",
				callee.Text, parameters[index].Name.Text, article(found.parameters[index]), article(argumentType))
			argumentOK = false
		}
		ok = ok && argumentOK
	}
	if found.result == "" {
		return "", false
	}
	return found.result, ok
}

func describeParameters(found *signature) string {
	var parts []string
	for _, parameter := range found.function.Parameters {
		parts = append(parts, parameter.Name.Text+": "+parameter.Type.Name.Text)
	}
	switch len(parts) {
	case 0:
		return "no values"
	case 1:
		return "1 value (" + parts[0] + ")"
	}
	return fmt.Sprintf("%d values (%s)", len(parts), strings.Join(parts, ", "))
}

func (checker *checker) ratio(call *syntax.Call, in *scope) (value.Type, bool) {
	ok := true
	if len(call.Arguments) != 2 {
		checker.report(call.Start(), call.End(), "Ratio takes two Ints, the top and bottom of the fraction, as in Ratio(1, 50); "+
			"this call gives %d", len(call.Arguments))
		ok = false
	}
	for _, argument := range call.Arguments {
		if argument.Label != nil {
			checker.report(argument.Label.Start, argument.Label.End, "Ratio's two numbers have no labels: write Ratio(1, 50)")
			ok = false
		}
		argumentType, argumentOK := checker.expr(argument.Value, in)
		if argumentOK && argumentType != value.IntType {
			checker.report(argument.Value.Start(), argument.Value.End(), "Ratio is made from two Ints, but this is %s",
				article(argumentType))
			argumentOK = false
		}
		ok = ok && argumentOK
	}
	return value.RatioType, ok
}

// findRepetition reports functions that call themselves, directly or through
// others. Every repetition that might not stop must declare a limit (chapter
// 10.4), and AMP has no way to write one yet, nor to stop (there is no if).
func (checker *checker) findRepetition(functions []*syntax.Function) {
	const (
		unvisited = iota
		visiting
		done
	)
	state := map[string]int{}
	var path []string
	var visit func(name string)
	visit = func(name string) {
		state[name] = visiting
		path = append(path, name)
		for _, callee := range checker.calls[name] {
			switch state[callee.Text] {
			case visiting:
				start := 0
				for path[start] != callee.Text {
					start++
				}
				loop := append(append([]string(nil), path[start:]...), callee.Text)
				checker.report(callee.Start, callee.End, "%s goes round in a loop (%s): a function can't call itself, "+
					"directly or through others, until AMP has a way to declare a repetition's limit (chapter 10.4)",
					callee.Text, strings.Join(loop, " calls "))
			case unvisited:
				visit(callee.Text)
			}
		}
		path = path[:len(path)-1]
		state[name] = done
	}
	for _, function := range functions {
		if state[function.Name.Text] == unvisited {
			visit(function.Name.Text)
		}
	}
}

func article(valueType value.Type) string {
	if valueType == value.IntType {
		return "an Int"
	}
	return "a " + string(valueType)
}
