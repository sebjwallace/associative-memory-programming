// Package check checks a program before it runs (chapter 3): every name is
// declared before it is used, every value has the type written next to it,
// and types are never mixed. Constants are worked out here too, because a
// const is known before the program runs (chapter 4.3).
package check

import (
	"fmt"

	"github.com/sebjwallace/associative-memory-programming/internal/eval"
	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// Program is a checked program, ready to run.
type Program struct {
	Declarations []Declaration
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

type declared struct {
	declaration *syntax.Declaration
	valueType   value.Type // empty when the declaration had a problem
}

type checker struct {
	problems []source.Problem
	// everywhere holds every declaration in the file, so a name used too early
	// can be told apart from a name that doesn't exist.
	everywhere map[string]*syntax.Declaration
	visible    map[string]declared
	constants  eval.Values
}

// Check checks a parsed file.
func Check(file *syntax.File) (*Program, []source.Problem) {
	checker := &checker{
		everywhere: map[string]*syntax.Declaration{},
		visible:    map[string]declared{},
		constants:  eval.Values{},
	}
	for _, declaration := range file.Declarations {
		if _, taken := checker.everywhere[declaration.Name.Text]; !taken {
			checker.everywhere[declaration.Name.Text] = declaration
		}
	}

	program := &Program{}
	for _, declaration := range file.Declarations {
		if checked, ok := checker.declaration(declaration); ok {
			program.Declarations = append(program.Declarations, checked)
		}
	}
	return program, checker.problems
}

// Source lexes, parses and checks source text, with every problem found.
func Source(text string) (*Program, []source.Problem) {
	file, problems := syntax.LexAndParse(text)
	program, checkProblems := Check(file)
	return program, source.InOrder(append(problems, checkProblems...))
}

func (checker *checker) report(start, end source.Pos, format string, arguments ...any) {
	checker.problems = append(checker.problems, source.Problem{
		Stage: source.Checking, Start: start, End: end, Message: fmt.Sprintf(format, arguments...),
	})
}

func (checker *checker) declaration(declaration *syntax.Declaration) (Declaration, bool) {
	name := declaration.Name
	if earlier, taken := checker.visible[name.Text]; taken {
		checker.report(name.Start, name.End, "%s is already declared on line %d: a name always means one value, "+
			"so it can't be declared again", name.Text, earlier.declaration.Name.Start.Line)
		return Declaration{}, false
	}

	declaredType, typeOK := checker.typeExpr(declaration.Type)
	valueType, valueOK := checker.expr(declaration.Value, declaration)
	ok := typeOK && valueOK
	if ok && valueType != declaredType {
		checker.report(declaration.Value.Start(), declaration.Value.End(),
			"%s is declared as %s, but its value is %s", name.Text, declaredType, article(valueType))
		ok = false
	}
	if !ok {
		checker.visible[name.Text] = declared{declaration: declaration}
		return Declaration{}, false
	}

	checked := Declaration{Syntax: declaration, Type: declaredType}
	if declaration.IsConst() {
		constant, problem := eval.Expr(declaration.Value, checker.constants)
		if problem != nil {
			problem.Message += " (found before running, because " + name.Text + " is a const)"
			checker.problems = append(checker.problems, *problem)
			checker.visible[name.Text] = declared{declaration: declaration}
			return Declaration{}, false
		}
		checked.Value = constant
		checker.constants[name.Text] = constant
	}
	checker.visible[name.Text] = declared{declaration: declaration, valueType: declaredType}
	return checked, true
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

// expr gives the type of an expression inside a declaration, reporting what
// is wrong with it.
func (checker *checker) expr(expr syntax.Expr, inside *syntax.Declaration) (value.Type, bool) {
	switch expr := expr.(type) {
	case *syntax.Literal:
		literal, literalError := eval.Literal(expr.Token)
		if literalError != nil {
			checker.report(expr.Start(), expr.End(), "%s", literalError.Error())
			return "", false
		}
		return literal.Type(), true
	case *syntax.NameRef:
		return checker.name(expr.Name, inside)
	case *syntax.Group:
		return checker.expr(expr.Inner, inside)
	case *syntax.Unary:
		operand, ok := checker.expr(expr.Operand, inside)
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
		left, leftOK := checker.expr(expr.Left, inside)
		right, rightOK := checker.expr(expr.Right, inside)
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
		return checker.call(expr, inside)
	}
	checker.report(expr.Start(), expr.End(), "this expression can't be checked yet")
	return "", false
}

func (checker *checker) name(name syntax.Token, inside *syntax.Declaration) (value.Type, bool) {
	found, visible := checker.visible[name.Text]
	switch {
	case !visible && name.Text == inside.Name.Text:
		checker.report(name.Start, name.End, "%s is used in its own declaration, before it has a value", name.Text)
		return "", false
	case !visible && checker.everywhere[name.Text] != nil:
		checker.report(name.Start, name.End, "%s is used before it is declared, on line %d: declare it first",
			name.Text, checker.everywhere[name.Text].Name.Start.Line)
		return "", false
	case !visible:
		checker.report(name.Start, name.End, "nothing called %s has been declared", name.Text)
		return "", false
	case found.valueType == "":
		return "", false // its own declaration had a problem, already reported
	case inside.IsConst() && !found.declaration.IsConst():
		checker.report(name.Start, name.End, "%s is a const, so it can only use other consts, but %s is a let "+
			"(its value is only known once the program runs)", inside.Name.Text, name.Text)
		return "", false
	}
	return found.valueType, true
}

func (checker *checker) call(call *syntax.Call, inside *syntax.Declaration) (value.Type, bool) {
	callee := call.Callee
	if callee.Text != "Ratio" {
		if what, later := laterTypes[callee.Text]; later {
			checker.report(callee.Start, callee.End, "%s is part of AMP, but %s aren't built yet", callee.Text, what)
		} else {
			checker.report(callee.Start, callee.End, "there is nothing called %s to call: so far the only call is Ratio(top, bottom)", callee.Text)
		}
		return "", false
	}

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
		argumentType, argumentOK := checker.expr(argument.Value, inside)
		if argumentOK && argumentType != value.IntType {
			checker.report(argument.Value.Start(), argument.Value.End(), "Ratio is made from two Ints, but this is %s",
				article(argumentType))
			argumentOK = false
		}
		ok = ok && argumentOK
	}
	return value.RatioType, ok
}

func article(valueType value.Type) string {
	if valueType == value.IntType {
		return "an Int"
	}
	return "a " + string(valueType)
}

// Run runs a checked program, giving every name its value in order.
func (program *Program) Run() ([]eval.Binding, *source.Problem) {
	var declarations []eval.Binding
	for _, declaration := range program.Declarations {
		declarations = append(declarations, eval.Binding{
			Declaration: declaration.Syntax, Type: declaration.Type, Value: declaration.Value,
		})
	}
	return eval.Run(declarations)
}
