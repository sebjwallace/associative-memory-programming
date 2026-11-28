// Package check checks a program before it runs (chapter 3): every name is
// declared before it is used, every value has the type written next to it,
// types are never mixed, cell sets of different volumes never meet, and every
// call matches the function it calls. Whatever can be known before running is
// worked out here too: constants (chapter 4.3), and the sizes of volumes made
// from constants, so their indexes can be checked (chapter 5.2).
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

// ordinaryTypes are the types with no parameters built so far.
var ordinaryTypes = map[string]value.Type{
	"Int": value.IntType, "Ratio": value.RatioType, "Text": value.TextType, "Bool": value.BoolType,
	"Volume": value.VolumeType,
}

// laterTypes are AMP's types that are specified but not built yet.
var laterTypes = map[string]string{
	"List": "lists", "Encoder": "encoders", "Encoding": "encodings", "Assembly": "assemblies",
	"Result": "results", "Heat": "heat", "HeatModel": "heat models", "Source": "sources",
}

const typesSoFar = "so far values are Int, Ratio, Text, Bool, Volume or CellSet[volume]"

// signature is what a call needs to know about a function.
type signature struct {
	function   *syntax.Function
	parameters []value.Type // an unknown type marks a parameter with a problem
	result     value.Type   // unknown when the return type has a problem
}

// named is a name visible in a scope, and what is known about it.
type named struct {
	token     syntax.Token
	isConst   bool
	valueType value.Type // unknown when its declaration had a problem
	what      string     // "a let", "a const", "a parameter"
	// For a volume made from constants: its size and shape (nil for none),
	// known before running.
	volumeSize  int
	volumeShape []int
}

// scope is where an expression is checked: the top of the file, a function's
// body, or a function's signature.
type scope struct {
	function *syntax.Function // nil at the top of the file
	// everywhere holds every name declared in the scope, so a name used too
	// early can be told apart from a name that doesn't exist.
	everywhere map[string]syntax.Token
	visible    map[string]named
	current    *syntax.Declaration // the declaration being checked, if any
}

func newScope(function *syntax.Function) *scope {
	return &scope{function: function, everywhere: map[string]syntax.Token{}, visible: map[string]named{}}
}

type checker struct {
	problems  []source.Problem
	functions map[string]*signature
	top       *scope
	constants eval.Values
	calls     map[string][]syntax.Token // the functions each function calls
	// volumeProblem is why the last knownVolume couldn't make a volume from
	// its constants, if that was the reason.
	volumeProblem error
}

// Check checks a parsed file.
func Check(file *syntax.File) (*Program, []source.Problem) {
	checker := &checker{
		functions: map[string]*signature{},
		top:       newScope(nil),
		constants: eval.Values{},
		calls:     map[string][]syntax.Token{},
	}
	program := &Program{Functions: eval.Functions{}}

	for _, declaration := range file.Declarations {
		name := declaration.Name.Text
		if _, taken := checker.top.everywhere[name]; !taken {
			checker.top.everywhere[name] = declaration.Name
		}
	}
	// Functions can be called from anywhere in the file, so their signatures
	// are read first. A signature can only name the volumes it is given, so
	// nothing else needs to be known to read one.
	for _, function := range file.Functions {
		checker.signature(function)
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
	return eval.Run(program.bindings(), program.Functions)
}

// Trace runs a checked program and records every point of the run, for
// stepping through it.
func (program *Program) Trace() *eval.Trace {
	trace, _, _ := eval.RunTraced(program.bindings(), program.Functions)
	return trace
}

func (program *Program) bindings() []eval.Binding {
	var declarations []eval.Binding
	for _, declaration := range program.Declarations {
		declarations = append(declarations, eval.Binding{
			Declaration: declaration.Syntax, Type: declaration.Type, Value: declaration.Value,
		})
	}
	return declarations
}

func (checker *checker) report(start, end source.Pos, format string, arguments ...any) {
	checker.problems = append(checker.problems, source.Problem{
		Stage: source.Checking, Start: start, End: end, Message: fmt.Sprintf(format, arguments...),
	})
}

func (checker *checker) reportAt(expr syntax.Expr, format string, arguments ...any) {
	checker.report(expr.Start(), expr.End(), format, arguments...)
}

// ── Signatures and declarations ─────────────────────────────────────────────

func (checker *checker) signature(function *syntax.Function) {
	name := function.Name
	if earlier, taken := checker.functions[name.Text]; taken {
		checker.report(name.Start, name.End, "a function called %s is already declared on line %d",
			name.Text, earlier.function.Name.Start.Line)
		return
	}

	// The volumes a function is given are the only ones its signature can
	// name, as in fn find(fruit: Volume) -> CellSet[fruit].
	given := newScope(function)
	for _, parameter := range function.Parameters {
		if parameter.Type.Name.Text == "Volume" && len(parameter.Type.Parameters) == 0 {
			given.visible[parameter.Name.Text] = named{token: parameter.Name, valueType: value.VolumeType, what: "a parameter"}
		}
	}

	found := &signature{function: function}
	seen := map[string]bool{}
	for _, parameter := range function.Parameters {
		parameterType, ok := checker.typeExpr(parameter.Type, given)
		if parameter.Mut != nil && ok && parameterType.Kind != value.VolumeKind {
			checker.report(parameter.Mut.Start, parameter.Mut.End, "mut marks a volume that a function changes, "+
				"but %s is %s, and values never change", parameter.Name.Text, parameterType.Describe())
			ok = false
		}
		if seen[parameter.Name.Text] {
			checker.report(parameter.Name.Start, parameter.Name.End, "%s has two parameters called %s", name.Text, parameter.Name.Text)
			ok = false
		}
		seen[parameter.Name.Text] = true
		if !ok {
			parameterType = value.NoType
		}
		found.parameters = append(found.parameters, parameterType)
	}
	if result, ok := checker.typeExpr(function.ReturnType, given); ok {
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
		return value.NoType, false
	}
	entry := named{token: name, isConst: declaration.IsConst(), what: "a let"}
	if declaration.IsConst() {
		entry.what = "a const"
	}

	in.current = declaration
	declaredType, typeOK := checker.typeExpr(declaration.Type, in)
	valueType, valueOK := checker.expr(declaration.Value, in)
	in.current = nil
	ok := typeOK && valueOK
	if ok && valueType != declaredType {
		checker.reportAt(declaration.Value, "%s is declared as %s, but its value is %s",
			name.Text, declaredType, valueType.Describe())
		ok = false
	}
	if ok && declaredType.Kind == value.VolumeKind {
		ok = checker.volumeDeclaration(declaration, in, &entry)
	}
	if typeOK && declaration.IsConst() && (declaredType.Kind == value.VolumeKind || declaredType.Kind == value.CellSetKind) {
		checker.report(declaration.Keyword.Start, declaration.Keyword.End, "a volume is part of the substrate, which changes as "+
			"the program runs, so %s can't be a const: declare it with let", name.Text)
		ok = false
	}
	if ok {
		entry.valueType = declaredType
	}
	in.visible[name.Text] = entry
	return declaredType, ok
}

// volumeDeclaration checks what makes a volume: a new volume must be made, so
// that each volume has exactly one name, and the name in CellSet[fruit] always
// means one volume. When its size comes from constants, it is worked out now.
func (checker *checker) volumeDeclaration(declaration *syntax.Declaration, in *scope, entry *named) bool {
	made := unwrap(declaration.Value)
	if reference, isName := made.(*syntax.NameRef); isName {
		checker.reportAt(declaration.Value, "%s is already a volume, and a volume has only one name: use %s itself",
			reference.Name.Text, reference.Name.Text)
		return false
	}
	if call, isCall := made.(*syntax.Call); isCall && call.Callee.Text == "Volume" {
		if volume, known := checker.knownVolume(call, in); known {
			entry.volumeSize, entry.volumeShape = volume.Size, volume.Shape
		}
	}
	return true
}

// body checks a function's body: its lets, then the value it returns.
func (checker *checker) body(function *syntax.Function) bool {
	found := checker.functions[function.Name.Text]
	in := newScope(function)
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
	if resultOK && found.result.Known() && resultType != found.result {
		checker.reportAt(function.Result, "%s returns %s, but this is %s",
			function.Name.Text, found.result.Describe(), resultType.Describe())
		resultOK = false
	}
	if resultOK && resultType.Kind == value.VolumeKind {
		if reference, isName := unwrap(function.Result).(*syntax.NameRef); isName && in.visible[reference.Name.Text].what == "a parameter" {
			checker.reportAt(function.Result, "%s returns a new volume, but %s was given to it, and a volume has only one name",
				function.Name.Text, reference.Name.Text)
			resultOK = false
		}
	}
	for _, parameterType := range found.parameters {
		ok = ok && parameterType.Known()
	}
	return ok && resultOK && found.result.Known()
}

// ── Types ───────────────────────────────────────────────────────────────────

func (checker *checker) typeExpr(typeExpr *syntax.TypeExpr, in *scope) (value.Type, bool) {
	name := typeExpr.Name
	if name.Text == "CellSet" {
		return checker.cellSetType(typeExpr, in)
	}
	if ordinary, known := ordinaryTypes[name.Text]; known {
		if len(typeExpr.Parameters) > 0 {
			checker.report(typeExpr.Start(), typeExpr.End(), "%s has no parameters: write just %s", name.Text, name.Text)
			return value.NoType, false
		}
		return ordinary, true
	}
	if what, later := laterTypes[name.Text]; later {
		checker.report(name.Start, name.End, "%s is part of AMP, but %s aren't built yet: %s", name.Text, what, typesSoFar)
		return value.NoType, false
	}
	checker.report(name.Start, name.End, "there is no type called %s: %s", name.Text, typesSoFar)
	return value.NoType, false
}

// cellSetType reads CellSet[fruit], which must name a volume visible here.
func (checker *checker) cellSetType(typeExpr *syntax.TypeExpr, in *scope) (value.Type, bool) {
	if len(typeExpr.Parameters) != 1 {
		checker.report(typeExpr.Start(), typeExpr.End(), "a CellSet belongs to one volume, written in brackets: CellSet[fruit]")
		return value.NoType, false
	}
	volume := typeExpr.Parameters[0]
	found, visible := in.visible[volume.Text]
	switch {
	case visible && found.valueType.Kind == value.VolumeKind:
		return value.CellSetType(volume.Text), true
	case visible && !found.valueType.Known():
		return value.NoType, false // its declaration had a problem, already reported
	case visible:
		checker.report(volume.Start, volume.End, "%s is %s, not a volume: a CellSet belongs to a volume", volume.Text, found.valueType.Describe())
	case in.function != nil && in.everywhere[volume.Text].Text == "" && checker.top.everywhere[volume.Text].Text != "":
		checker.report(volume.Start, volume.End, "%s can only use the volumes it is given, but %s is a volume at the top of the file: "+
			"give it to %s as a parameter, as in (%s: Volume, ...)", in.function.Name.Text, volume.Text, in.function.Name.Text, volume.Text)
	case in.everywhere[volume.Text].Text != "":
		checker.report(volume.Start, volume.End, "%s is used before it is declared, on line %d: declare the volume first",
			volume.Text, in.everywhere[volume.Text].Start.Line)
	default:
		checker.report(volume.Start, volume.End, "there is no volume called %s here", volume.Text)
	}
	return value.NoType, false
}

// ── Expressions ─────────────────────────────────────────────────────────────

// expr gives the type of an expression, reporting what is wrong with it.
func (checker *checker) expr(expr syntax.Expr, in *scope) (value.Type, bool) {
	switch expr := expr.(type) {
	case *syntax.Literal:
		literal, literalError := eval.Literal(expr.Token)
		if literalError != nil {
			checker.reportAt(expr, "%s", literalError.Error())
			return value.NoType, false
		}
		return literal.Type(), true
	case *syntax.NameRef:
		return checker.name(expr.Name, in)
	case *syntax.Group:
		return checker.expr(expr.Inner, in)
	case *syntax.Unary:
		operand, ok := checker.expr(expr.Operand, in)
		if !ok {
			return value.NoType, false
		}
		negated, failure := value.NegateType(operand)
		if failure != nil {
			checker.reportAt(expr, "%s", failure.Error())
			return value.NoType, false
		}
		return negated, true
	case *syntax.Binary:
		left, leftOK := checker.expr(expr.Left, in)
		right, rightOK := checker.expr(expr.Right, in)
		if !leftOK || !rightOK {
			return value.NoType, false
		}
		result, failure := value.BinaryType(eval.OperatorOf(expr.Operator), left, right)
		if failure != nil {
			checker.reportAt(expr, "%s", failure.Error())
			return value.NoType, false
		}
		return result, true
	case *syntax.Call:
		return checker.call(expr, in)
	case *syntax.Cells:
		return checker.cells(expr, in)
	case *syntax.Field:
		return checker.field(expr, in)
	case *syntax.Method:
		return checker.method(expr, in)
	case *syntax.Range:
		checker.reportAt(expr, "a range made with to can only be a volume's density, for now: "+
			"AMP has no type for a range on its own yet")
		return value.NoType, false
	case *syntax.List:
		checker.reportAt(expr, "a list in brackets can only be a volume's shape, for now, as in shape: [12, 8]: "+
			"List isn't built yet")
		return value.NoType, false
	}
	checker.reportAt(expr, "this expression can't be checked yet")
	return value.NoType, false
}

func (checker *checker) name(name syntax.Token, in *scope) (value.Type, bool) {
	found, visible := in.visible[name.Text]
	inConst := in.current != nil && in.current.IsConst()
	switch {
	case !visible && in.current != nil && name.Text == in.current.Name.Text:
		checker.report(name.Start, name.End, "%s is used in its own declaration, before it has a value", name.Text)
		return value.NoType, false
	case !visible && in.everywhere[name.Text].Text != "":
		checker.report(name.Start, name.End, "%s is used before it is declared, on line %d: declare it first",
			name.Text, in.everywhere[name.Text].Start.Line)
		return value.NoType, false
	case !visible && in.function != nil && checker.top.everywhere[name.Text].Text != "":
		checker.report(name.Start, name.End, "%s can only use its parameters, its own lets and constants, but %s is a let "+
			"at the top of the file: pass it in as a parameter", in.function.Name.Text, name.Text)
		return value.NoType, false
	case !visible && checker.functions[name.Text] != nil:
		checker.report(name.Start, name.End, "%s is a function: to use it, call it, as in %s(...)", name.Text, name.Text)
		return value.NoType, false
	case !visible:
		checker.report(name.Start, name.End, "nothing called %s has been declared", name.Text)
		return value.NoType, false
	case !found.valueType.Known():
		return value.NoType, false // its own declaration had a problem, already reported
	case inConst && !found.isConst:
		checker.report(name.Start, name.End, "%s is a const, so it can only use other consts, but %s is %s "+
			"(its value is only known once the program runs)", in.current.Name.Text, name.Text, found.what)
		return value.NoType, false
	}
	return found.valueType, true
}

// cells checks fruit{3, 7}: the cells picked from a volume by index.
func (checker *checker) cells(cells *syntax.Cells, in *scope) (value.Type, bool) {
	volumeType, ok := checker.name(cells.Volume, in)
	if ok && volumeType.Kind != value.VolumeKind {
		checker.report(cells.Volume.Start, cells.Volume.End, "%s is %s, not a volume: { } picks cells from a volume",
			cells.Volume.Text, volumeType.Describe())
		ok = false
	}
	size := in.visible[cells.Volume.Text].volumeSize
	for _, element := range cells.Elements {
		if literal, isLiteral := element.(*syntax.Literal); isLiteral && literal.Token.Kind == syntax.TextLit {
			checker.reportAt(element, "a cell is picked by its index, a bare number: picking cells by a label in quotes, "+
				"as in fruit{words{\"red\"}}, comes with encoders, which aren't built yet")
			ok = false
			continue
		}
		elementType, elementOK := checker.expr(element, in)
		if elementOK && elementType != value.IntType {
			checker.reportAt(element, "a cell is picked by its index, an Int, but this is %s", elementType.Describe())
			elementOK = false
		}
		if elementOK && size > 0 {
			if index, known := checker.constant(element, in); known {
				sized := &value.Volume{Name: cells.Volume.Text, Size: size}
				if _, outside := value.NewCellSet(sized, []value.Int{index.(value.Int)}); outside != nil {
					checker.reportAt(element, "%s", outside.Error())
					elementOK = false
				}
			}
		}
		ok = ok && elementOK
	}
	if !ok {
		return value.NoType, false
	}
	return value.CellSetType(cells.Volume.Text), true
}

// field checks apple.size and the other fields of a value.
func (checker *checker) field(field *syntax.Field, in *scope) (value.Type, bool) {
	targetType, ok := checker.expr(field.Target, in)
	if !ok {
		return value.NoType, false
	}
	name := field.Name.Text
	switch {
	case targetType.Kind == value.VolumeKind && name == "size":
		return value.IntType, true
	case targetType.Kind == value.CellSetKind && name == "size":
		return value.IntType, true
	case targetType.Kind == value.VolumeKind && (name == "activity" || name == "heat"):
		checker.report(field.Name.Start, field.Name.End, "%s reads a volume as it runs, and volumes don't run yet: "+
			"activity and heat come with the engine", name)
	case targetType.Kind == value.VolumeKind:
		checker.report(field.Name.Start, field.Name.End, "a Volume has no field called %s: so far it has size", name)
	case targetType.Kind == value.CellSetKind:
		checker.report(field.Name.Start, field.Name.End, "a CellSet has no field called %s: so far it has size", name)
	default:
		checker.report(field.Name.Start, field.Name.End, "%s values have no fields", targetType)
	}
	return value.NoType, false
}

func (checker *checker) call(call *syntax.Call, in *scope) (value.Type, bool) {
	callee := call.Callee
	switch callee.Text {
	case "Ratio":
		return checker.ratio(call, in)
	case "Volume":
		return checker.volume(call, in)
	}
	found, known := checker.functions[callee.Text]
	switch {
	case !known && laterTypes[callee.Text] != "":
		checker.report(callee.Start, callee.End, "%s is part of AMP, but %s aren't built yet", callee.Text, laterTypes[callee.Text])
		return value.NoType, false
	case !known && callee.Kind == syntax.TypeName:
		checker.report(callee.Start, callee.End, "there is no type called %s to make: so far there are Ratio(top, bottom) "+
			"and Volume(size:, density:)", callee.Text)
		return value.NoType, false
	case !known:
		checker.report(callee.Start, callee.End, "there is no function called %s", callee.Text)
		return value.NoType, false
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
		checker.reportAt(call, "%s takes %s, but this call gives %d", callee.Text, describeParameters(found), len(call.Arguments))
		ok = false
	}

	// The volumes given to the function stand in for its Volume parameters:
	// calling find(fruit: Volume) -> CellSet[fruit] with apples gives a
	// CellSet[apples].
	given := map[string]string{}
	for index, argument := range call.Arguments {
		if index < len(parameters) && found.parameters[index].Kind == value.VolumeKind {
			if reference, isName := unwrap(argument.Value).(*syntax.NameRef); isName {
				given[parameters[index].Name.Text] = reference.Name.Text
			}
		}
	}
	standIn := func(parameterType value.Type) (value.Type, bool) {
		if parameterType.Kind != value.CellSetKind {
			return parameterType, true
		}
		volume, known := given[parameterType.Volume]
		return value.CellSetType(volume), known
	}

	for index, argument := range call.Arguments {
		if argument.Label != nil && index < len(parameters) && argument.Label.Text != parameters[index].Name.Text {
			checker.report(argument.Label.Start, argument.Label.End, "the value in place %d goes to %s's parameter %s, "+
				"but it is labelled %s: labels must match the parameters, in order", index+1, callee.Text,
				parameters[index].Name.Text, argument.Label.Text)
			ok = false
		}
		argumentType, argumentOK := checker.expr(argument.Value, in)
		if !argumentOK || index >= len(parameters) || !found.parameters[index].Known() {
			ok = ok && argumentOK
			continue
		}
		expected, knownVolume := standIn(found.parameters[index])
		switch {
		case expected.Kind == value.VolumeKind && argumentType.Kind == value.VolumeKind && given[parameters[index].Name.Text] == "":
			checker.reportAt(argument.Value, "pass a volume to %s by its name: declare it with let first, "+
				"so that its cell sets have a volume to name", callee.Text)
			argumentOK = false
		case knownVolume && argumentType != expected:
			checker.reportAt(argument.Value, "%s's parameter %s is %s, but this is %s",
				callee.Text, parameters[index].Name.Text, expected.Describe(), argumentType.Describe())
			argumentOK = false
		}
		ok = ok && argumentOK
	}
	if !found.result.Known() {
		return value.NoType, false
	}
	result, knownVolume := standIn(found.result)
	return result, ok && knownVolume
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
		checker.reportAt(call, "Ratio takes two Ints, the top and bottom of the fraction, as in Ratio(1, 50); "+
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
			checker.reportAt(argument.Value, "Ratio is made from two Ints, but this is %s", argumentType.Describe())
			argumentOK = false
		}
		ok = ok && argumentOK
	}
	return value.RatioType, ok
}

const volumeExample = "Volume(size: 64, density: 2% to 10%), or Volume(shape: [12, 8], density: 2% to 10%)"

// volume checks Volume(size: 64, density: 2% to 10%), and the same with a
// shape in place of the size: Volume(shape: [12, 8], ...). The density may
// also be a single ratio, where it rests and rises no further.
func (checker *checker) volume(call *syntax.Call, in *scope) (value.Type, bool) {
	if len(call.Arguments) != 2 {
		checker.reportAt(call, "Volume takes a size or a shape, and a density, labelled, as in %s; this call gives %d",
			volumeExample, len(call.Arguments))
		return value.NoType, false
	}
	first, second := call.Arguments[0].Label, call.Arguments[1].Label
	if first == nil || (first.Text != "size" && first.Text != "shape") || second == nil || second.Text != "density" {
		checker.reportAt(call, "Volume's values are labelled, a size or a shape and then a density, as in %s", volumeExample)
		return value.NoType, false
	}
	ok := true
	for index, argument := range call.Arguments {
		if index == 0 && first.Text == "shape" {
			ok = checker.shape(argument.Value, in) && ok
			continue
		}
		if index == 0 {
			sizeType, sizeOK := checker.expr(argument.Value, in)
			if sizeOK && sizeType != value.IntType {
				checker.reportAt(argument.Value, "a volume's size is how many cells it has, an Int, but this is %s", sizeType.Describe())
				sizeOK = false
			}
			ok = ok && sizeOK
			continue
		}
		for _, end := range densityEnds(argument.Value) {
			endType, endOK := checker.expr(end, in)
			if endOK && endType != value.RatioType {
				checker.reportAt(end, "a volume's density is the share of its cells that may be active, a Ratio such as 2%%, "+
					"but this is %s", endType.Describe())
				endOK = false
			}
			ok = ok && endOK
		}
	}
	if ok {
		// Made from constants, the volume can be checked before running.
		if _, known := checker.knownVolume(call, in); !known && checker.volumeProblem != nil {
			checker.reportAt(call, "%s", checker.volumeProblem.Error())
			checker.volumeProblem = nil
			ok = false
		}
	}
	return value.VolumeType, ok
}

// shape checks a volume's shape: so many places along each dimension, as in
// [12, 8].
func (checker *checker) shape(shape syntax.Expr, in *scope) bool {
	list, isList := shape.(*syntax.List)
	if !isList || len(list.Elements) == 0 {
		checker.reportAt(shape, "a volume's shape is the number of places along each dimension, in brackets, as in shape: [12, 8]")
		return false
	}
	ok := true
	for _, along := range list.Elements {
		alongType, alongOK := checker.expr(along, in)
		if alongOK && alongType != value.IntType {
			checker.reportAt(along, "a shape counts places along each dimension, in Ints, but this is %s", alongType.Describe())
			alongOK = false
		}
		ok = ok && alongOK
	}
	return ok
}

// method checks a method call on a value: so far, table.at(3, 2), the cell at
// those coordinates of a shaped volume.
func (checker *checker) method(method *syntax.Method, in *scope) (value.Type, bool) {
	targetType, ok := checker.expr(method.Target, in)
	if !ok {
		return value.NoType, false
	}
	name := method.Name
	switch {
	case targetType.Kind == value.VolumeKind && name.Text == "at":
	case name.Text == "encode":
		checker.report(name.Start, name.End, "encode is a method of an encoder, and encoders aren't built yet")
		return value.NoType, false
	case targetType.Kind == value.VolumeKind:
		checker.report(name.Start, name.End, "a Volume has no method called %s: so far it has .at(...), for a shaped volume", name.Text)
		return value.NoType, false
	default:
		checker.report(name.Start, name.End, "%s has no methods", targetType.Describe())
		return value.NoType, false
	}

	reference, isName := unwrap(method.Target).(*syntax.NameRef)
	if !isName {
		checker.reportAt(method.Target, "use .at on a volume by its name, so the cell set it gives has a volume to name")
		return value.NoType, false
	}
	volume := reference.Name.Text
	known := in.visible[volume]
	if known.volumeSize > 0 && known.volumeShape == nil {
		checker.report(name.Start, name.End, "%s has no shape, so its cells have no coordinates: make it with "+
			"Volume(shape: [...], ...) to use .at, or pick cells by index, as in %s{3}", volume, volume)
		return value.NoType, false
	}
	if known.volumeShape != nil && len(method.Arguments) != len(known.volumeShape) {
		checker.reportAt(method, "%s has %d dimensions, so .at takes %d coordinates, but this gives %d", volume,
			len(known.volumeShape), len(known.volumeShape), len(method.Arguments))
		return value.NoType, false
	}
	for dimension, argument := range method.Arguments {
		if argument.Label != nil {
			checker.report(argument.Label.Start, argument.Label.End, "coordinates have no labels: write %s.at(3, 2)", volume)
			ok = false
		}
		coordinateType, coordinateOK := checker.expr(argument.Value, in)
		if coordinateOK && coordinateType != value.IntType {
			checker.reportAt(argument.Value, "a coordinate is a place along a dimension, an Int, but this is %s", coordinateType.Describe())
			coordinateOK = false
		}
		if coordinateOK && known.volumeShape != nil {
			if coordinate, constant := checker.constant(argument.Value, in); constant {
				place := coordinate.(value.Int)
				if place.Compare(1) < 0 || place.Compare(known.volumeShape[dimension]) > 0 {
					checker.reportAt(argument.Value, "%s", value.CoordinateError(place.Show(), volume, dimension, known.volumeShape).Error())
					coordinateOK = false
				}
			}
		}
		ok = ok && coordinateOK
	}
	if !ok {
		return value.NoType, false
	}
	return value.CellSetType(volume), true
}

// densityEnds gives the ends of a density: both ends of a range, or the one
// ratio when it is a single value.
func densityEnds(density syntax.Expr) []syntax.Expr {
	if spread, isRange := density.(*syntax.Range); isRange {
		return []syntax.Expr{spread.Low, spread.High}
	}
	return []syntax.Expr{density}
}

// knownVolume makes the volume a Volume(...) call describes, when its size and
// density come from constants. When they do but no volume can be made, the
// reason is left in volumeProblem.
func (checker *checker) knownVolume(call *syntax.Call, in *scope) (*value.Volume, bool) {
	checker.volumeProblem = nil
	if len(call.Arguments) != 2 {
		return nil, false
	}
	ends := densityEnds(call.Arguments[1].Value)
	lowest, lowestKnown := checker.constant(ends[0], in)
	highest, highestKnown := checker.constant(ends[len(ends)-1], in)
	if !lowestKnown || !highestKnown {
		return nil, false
	}
	var volume *value.Volume
	var problem error
	if list, isShape := call.Arguments[0].Value.(*syntax.List); isShape && call.Arguments[0].Label.Text == "shape" {
		var shape []value.Int
		for _, along := range list.Elements {
			known, isKnown := checker.constant(along, in)
			if !isKnown {
				return nil, false
			}
			shape = append(shape, known.(value.Int))
		}
		volume, problem = value.NewShapedVolume(shape, lowest.(value.Ratio), highest.(value.Ratio))
	} else {
		size, sizeKnown := checker.constant(call.Arguments[0].Value, in)
		if !sizeKnown {
			return nil, false
		}
		volume, problem = value.NewVolume(size.(value.Int), lowest.(value.Ratio), highest.(value.Ratio))
	}
	if problem != nil {
		checker.volumeProblem = problem
		return nil, false
	}
	return volume, true
}

// constant works out an expression's value before running, when it is made
// only from literals and constants. It reports nothing: when the value can't
// be known yet, it is checked when the program runs.
func (checker *checker) constant(expr syntax.Expr, in *scope) (value.Value, bool) {
	if !isConstant(expr, in) {
		return nil, false
	}
	known, problem := eval.Expr(expr, eval.Scope{Values: checker.constants})
	return known, problem == nil
}

func isConstant(expr syntax.Expr, in *scope) bool {
	switch expr := expr.(type) {
	case *syntax.Literal:
		return true
	case *syntax.NameRef:
		found := in.visible[expr.Name.Text]
		return found.isConst && found.valueType.Known()
	case *syntax.Group:
		return isConstant(expr.Inner, in)
	case *syntax.Unary:
		return isConstant(expr.Operand, in)
	case *syntax.Binary:
		return isConstant(expr.Left, in) && isConstant(expr.Right, in)
	case *syntax.Call:
		if expr.Callee.Text != "Ratio" {
			return false
		}
		for _, argument := range expr.Arguments {
			if !isConstant(argument.Value, in) {
				return false
			}
		}
		return true
	}
	return false
}

// unwrap gives the expression inside any parentheses.
func unwrap(expr syntax.Expr) syntax.Expr {
	for {
		group, isGroup := expr.(*syntax.Group)
		if !isGroup {
			return expr
		}
		expr = group.Inner
	}
}

// ── Repetition ──────────────────────────────────────────────────────────────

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
