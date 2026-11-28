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
	Tests        []eval.TestCase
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
	"Volume": value.VolumeType, "Space": value.SpaceType, "Palette": value.PaletteType,
	"Encoder": value.EncoderType, "Encoding": value.EncodingType, "Source": value.SourceType,
}

// laterTypes are AMP's types that are specified but not built yet.
var laterTypes = map[string]string{
	"HeatModel": "heat models aren't",
}

const typesSoFar = "so far values are Int, Ratio, Text, Bool, Volume, Space, Palette, Encoder, Encoding, Source, " +
	"CellSet[volume or space], Assembly[volume], Result[volume], Heat[volume] or List[...]"

// signature is what a call needs to know about a function.
type signature struct {
	function   *syntax.Function
	parameters []value.Type // an unknown type marks a parameter with a problem
	changes    []bool       // which parameters are marked mut: volumes the function may write to
	result     value.Type   // unknown when the return type has a problem
}

// named is a name visible in a scope, and what is known about it.
type named struct {
	token     syntax.Token
	isConst   bool
	valueType value.Type // unknown when its declaration had a problem
	what      string     // "a let", "a const", "a parameter"
	// For a volume or space made from constants, what is known about it
	// before running: its number of cells, and the volume or space itself.
	cellCount int
	space     *value.Space
	volume    *value.Volume
	// For a volume: whether it may be written to here. At the top of the file
	// a program owns its volumes; in a function, only a parameter marked mut,
	// or a volume the function made itself.
	writable bool
}

// scope is where an expression is checked: the top of the file, a function's
// body, or a function's signature.
type scope struct {
	function *syntax.Function // nil at the top of the file
	test     *syntax.Test     // the test being checked, if this is a test's body
	// everywhere holds every name declared in the scope, so a name used too
	// early can be told apart from a name that doesn't exist.
	everywhere map[string]syntax.Token
	visible    map[string]named
	current    *syntax.Declaration // the declaration being checked, if any
	uses       map[string]int      // how many times each name has been used
}

func newScope(function *syntax.Function) *scope {
	return &scope{function: function, everywhere: map[string]syntax.Token{}, visible: map[string]named{}, uses: map[string]int{}}
}

type checker struct {
	problems  []source.Problem
	functions map[string]*signature
	top       *scope
	constants eval.Values
	calls     map[string][]syntax.Token // the functions each function calls
	tests     map[string]*syntax.Test   // the tests written so far, by name
	// madeProblem is why the last knownHolder couldn't make a volume or space
	// from its constants, if that was the reason.
	madeProblem error
}

// Check checks a parsed file.
func Check(file *syntax.File) (*Program, []source.Problem) {
	checker := &checker{
		functions: map[string]*signature{},
		top:       newScope(nil),
		constants: eval.Values{},
		calls:     map[string][]syntax.Token{},
		tests:     map[string]*syntax.Test{},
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
	// Declarations and tests are checked in the order written: a test sees
	// what is declared above it, as the program will have it when the test runs.
	nextTest := 0
	tests := file.Tests
	checkTestsBefore := func(offset int) {
		for nextTest < len(tests) && tests[nextTest].Start().Offset < offset {
			if checker.test(tests[nextTest]) {
				program.Tests = append(program.Tests, eval.TestCase{Test: tests[nextTest], After: len(program.Declarations)})
			}
			nextTest++
		}
	}
	for _, declaration := range file.Declarations {
		checkTestsBefore(declaration.Start().Offset)
		if checked, ok := checker.topDeclaration(declaration); ok {
			program.Declarations = append(program.Declarations, checked)
		}
	}
	checkTestsBefore(int(^uint(0) >> 1))
	for _, function := range file.Functions {
		if found := checker.functions[function.Name.Text]; found != nil && found.function == function && checker.body(function) {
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

// Test runs a checked program with its tests, each in its place, and gives
// how each went.
func (program *Program) Test() ([]eval.Binding, *source.Problem, []eval.TestOutcome) {
	return eval.RunTests(program.bindings(), program.Functions, program.Tests)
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
	if name.Text == "complete" || name.Text == "touch" {
		checker.report(name.Start, name.End, "%s is one of AMP's primitives for asking a volume, so it can't be declared again", name.Text)
		return
	}

	// The volumes and spaces a function is given are the only ones its
	// signature can name, as in fn find(fruit: Volume) -> CellSet[fruit].
	given := newScope(function)
	for _, parameter := range function.Parameters {
		if holder, holds := ordinaryTypes[parameter.Type.Name.Text]; holds && holder.HoldsCells() && len(parameter.Type.Parameters) == 0 {
			given.visible[parameter.Name.Text] = named{token: parameter.Name, valueType: holder, what: "a parameter"}
		}
	}

	found := &signature{function: function}
	seen := map[string]bool{}
	for _, parameter := range function.Parameters {
		parameterType, ok := checker.typeExpr(parameter.Type, given)
		if parameter.Mut != nil && ok && !parameterType.HoldsCells() {
			checker.report(parameter.Mut.Start, parameter.Mut.End, "mut marks a volume or space that a function changes, "+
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
		found.changes = append(found.changes, parameter.Mut != nil)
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
		if in != checker.top {
			// In a body, what was meant by the name from here on is unclear, so
			// later uses of it aren't reported again.
			in.visible[name.Text] = named{token: name, what: earlier.what}
		}
		return value.NoType, false
	}
	entry := named{token: name, isConst: declaration.IsConst(), what: "a let"}
	if declaration.IsConst() {
		entry.what = "a const"
	}

	in.current = declaration
	declaredType, typeOK := checker.typeExpr(declaration.Type, in)
	if typeOK && declaration.IsConst() && (declaredType.HoldsCells() || declaredType.BelongsToHolder()) {
		// Its value can't be known before running either, so there is no more to say about it.
		in.current = nil
		checker.report(declaration.Keyword.Start, declaration.Keyword.End, "%s is part of the substrate, which changes "+
			"as the program runs, so %s can't be a const: declare it with let", declaredType.Describe(), name.Text)
		in.visible[name.Text] = entry
		return value.NoType, false
	}
	valueType, valueOK := checker.expr(declaration.Value, in)
	in.current = nil
	ok := typeOK && valueOK
	if ok && valueType != declaredType {
		checker.reportAt(declaration.Value, "%s is declared as %s, but its value is %s",
			name.Text, declaredType, valueType.Describe())
		ok = false
	}
	if ok && declaredType.HoldsCells() {
		ok = checker.holderDeclaration(declaration, in, &entry)
	}
	if ok {
		entry.valueType = declaredType
	}
	in.visible[name.Text] = entry
	return declaredType, ok
}

// holderDeclaration checks what makes a volume or space: a new one must be
// made, so that each has exactly one name, and the name in CellSet[fruit]
// always means one of them. When it is made from constants, what can be known
// about it is worked out now.
func (checker *checker) holderDeclaration(declaration *syntax.Declaration, in *scope, entry *named) bool {
	made := unwrap(declaration.Value)
	if reference, isName := made.(*syntax.NameRef); isName {
		checker.reportAt(declaration.Value, "%s already has a name, and a volume or space has only one: use %s itself",
			reference.Name.Text, reference.Name.Text)
		return false
	}
	if call, isCall := made.(*syntax.Call); isCall {
		if known, isKnown := checker.knownHolder(call, in); isKnown {
			entry.cellCount = known.CellCount()
			entry.space, _ = known.(*value.Space)
			entry.volume, _ = known.(*value.Volume)
		}
	}
	entry.writable = true // a volume made here, at the top of the file or in a function, may be written to here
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
		in.visible[parameter.Name.Text] = named{token: parameter.Name, valueType: found.parameters[index], what: "a parameter",
			writable: found.changes[index]}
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
	ok = checker.resultsUsed(function.Body, in) && ok
	if resultOK && found.result.Known() && resultType != found.result {
		checker.reportAt(function.Result, "%s returns %s, but this is %s",
			function.Name.Text, found.result.Describe(), resultType.Describe())
		resultOK = false
	}
	if resultOK && resultType.HoldsCells() {
		if reference, isName := unwrap(function.Result).(*syntax.NameRef); isName && in.visible[reference.Name.Text].what == "a parameter" {
			checker.reportAt(function.Result, "%s returns a new %s, but %s was given to it, and a %s has only one name",
				function.Name.Text, strings.ToLower(resultType.String()), reference.Name.Text, strings.ToLower(resultType.String()))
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
	switch name.Text {
	case "CellSet", "Assembly", "Result", "Heat":
		return checker.cellSetType(typeExpr, in)
	case "List":
		return checker.listType(typeExpr, in)
	}
	if ordinary, known := ordinaryTypes[name.Text]; known {
		if len(typeExpr.Parameters) > 0 {
			checker.report(typeExpr.Start(), typeExpr.End(), "%s has no parameters: write just %s", name.Text, name.Text)
			return value.NoType, false
		}
		return ordinary, true
	}
	if what, later := laterTypes[name.Text]; later {
		checker.report(name.Start, name.End, "%s is part of AMP, but %s built yet: %s", name.Text, what, typesSoFar)
		return value.NoType, false
	}
	checker.report(name.Start, name.End, "there is no type called %s: %s", name.Text, typesSoFar)
	return value.NoType, false
}

// cellSetType reads CellSet[fruit], which must name a volume or space visible
// here, and Assembly[fruit], which must name a volume.
func (checker *checker) cellSetType(typeExpr *syntax.TypeExpr, in *scope) (value.Type, bool) {
	kind := typeExpr.Name.Text
	if len(typeExpr.Parameters) != 1 {
		checker.report(typeExpr.Start(), typeExpr.End(), "a %s belongs to one volume, written in brackets: %s[fruit]", kind, kind)
		return value.NoType, false
	}
	if len(typeExpr.Parameters[0].Parameters) > 0 {
		checker.report(typeExpr.Start(), typeExpr.End(), "a %s belongs to a volume, named in brackets: %s[fruit]", kind, kind)
		return value.NoType, false
	}
	volume := typeExpr.Parameters[0].Name
	found, visible := in.visible[volume.Text]
	make := func(holder string) value.Type {
		switch kind {
		case "Assembly":
			return value.AssemblyType(holder)
		case "Result":
			return value.ResultType(holder)
		case "Heat":
			return value.HeatType(holder)
		}
		return value.CellSetType(holder)
	}
	switch {
	case visible && kind != "CellSet" && found.valueType.Kind == value.SpaceKind:
		checker.report(volume.Start, volume.End, "%s is a space, and spaces hold activity, not structure: a %s belongs to "+
			"a volume (whether structure forms in spaces is an open question, chapter 13.11)", volume.Text, kind)
	case visible && found.valueType.HoldsCells():
		return make(volume.Text), true
	case visible && !found.valueType.Known():
		return value.NoType, false // its declaration had a problem, already reported
	case visible:
		checker.report(volume.Start, volume.End, "%s is %s, not a volume or space: a %s belongs to one", volume.Text,
			found.valueType.Describe(), kind)
	case in.function != nil && in.everywhere[volume.Text].Text == "" && checker.top.everywhere[volume.Text].Text != "":
		checker.report(volume.Start, volume.End, "%s can only use the volumes and spaces it is given, but %s is at the top of the file: "+
			"give it to %s as a parameter, as in (%s: Volume, ...)", in.function.Name.Text, volume.Text, in.function.Name.Text, volume.Text)
	case in.everywhere[volume.Text].Text != "":
		checker.report(volume.Start, volume.End, "%s is used before it is declared, on line %d: declare it first",
			volume.Text, in.everywhere[volume.Text].Start.Line)
	default:
		checker.report(volume.Start, volume.End, "there is no volume or space called %s here", volume.Text)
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
	case *syntax.Index:
		return checker.index(expr, in)
	case *syntax.Write:
		return checker.write(expr, in)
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
	if visible {
		in.uses[name.Text]++
	}
	inConst := in.current != nil && in.current.IsConst()
	switch {
	case !visible && in.current != nil && name.Text == in.current.Name.Text:
		checker.report(name.Start, name.End, "%s is used in its own declaration, before it has a value", name.Text)
		return value.NoType, false
	case !visible && in.everywhere[name.Text].Text != "":
		checker.report(name.Start, name.End, "%s is used before it is declared, on line %d: declare it first",
			name.Text, in.everywhere[name.Text].Start.Line)
		return value.NoType, false
	case !visible && in.test != nil && checker.top.everywhere[name.Text].Text != "":
		checker.report(name.Start, name.End, "%s is declared below this test, on line %d: a test sees what is declared above it",
			name.Text, checker.top.everywhere[name.Text].Start.Line)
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

// cells checks fruit{3, 7}: the cells picked from a volume or space by index.
func (checker *checker) cells(cells *syntax.Cells, in *scope) (value.Type, bool) {
	holderType, ok := checker.name(cells.Volume, in)
	if ok && holderType.Kind == value.EncoderKind {
		return checker.label(cells, in)
	}
	if ok && !holderType.HoldsCells() {
		checker.report(cells.Volume.Start, cells.Volume.End, "%s is %s, not a volume or space: { } picks cells from one",
			cells.Volume.Text, holderType.Describe())
		ok = false
	}
	count := in.visible[cells.Volume.Text].cellCount
	for _, element := range cells.Elements {
		if literal, isLiteral := element.(*syntax.Literal); isLiteral && literal.Token.Kind == syntax.TextLit {
			checker.reportAt(element, "a label in quotes belongs to an encoder: ask the encoder for it, as in %s{words{%s}}",
				cells.Volume.Text, literal.Token.Text)
			ok = false
			continue
		}
		elementType, elementOK := checker.expr(element, in)
		if elementOK && (elementType == value.EncodingType || elementType == value.ListType(value.EncodingType)) {
			if count > 0 {
				if known, constant := checker.constant(element, in); constant {
					if _, problem := value.FromEncodings(&sized{cells.Volume.Text, count}, encodingsOf(known)); problem != nil {
						checker.reportAt(element, "%s", problem.Error())
						elementOK = false
					}
				}
			}
			ok = ok && elementOK
			continue
		}
		if elementOK && elementType != value.IntType {
			checker.reportAt(element, "a cell is picked by its index, an Int, or by an encoding, but this is %s", elementType.Describe())
			elementOK = false
		}
		if elementOK && count > 0 {
			if index, known := checker.constant(element, in); known {
				if place := index.(value.Int); place.Compare(1) < 0 || place.Compare(count) > 0 {
					checker.reportAt(element, "%s", value.IndexError(place.Show(), cells.Volume.Text, count).Error())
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
	case (targetType.HoldsCells() || targetType.Kind == value.CellSetKind || targetType.Kind == value.PaletteKind) && name == "size":
		return value.IntType, true
	case targetType.Kind == value.SpaceKind && name == "capacity":
		return value.IntType, true
	case targetType.Kind == value.ListKind && name == "size":
		return value.IntType, true
	case targetType.Kind == value.EncodingKind && name == "label":
		return value.TextType, true
	case (targetType.Kind == value.EncodingKind || targetType.Kind == value.AssemblyKind) && name == "source":
		return value.SourceType, true
	case targetType.Kind == value.AssemblyKind && name == "cells":
		return value.CellSetType(targetType.Volume), true
	case targetType.Kind == value.AssemblyKind && name == "fixed":
		return value.BoolType, true
	case targetType.Kind == value.AssemblyKind && name == "size":
		return value.IntType, true
	case targetType.Kind == value.AssemblyKind:
		checker.report(field.Name.Start, field.Name.End, "an Assembly has no field called %s: so far it has cells, fixed, source and size", name)
		return value.NoType, false
	case targetType.Kind == value.ResultKind:
		return checker.resultField(field, targetType)
	case targetType.Kind == value.HeatKind:
		return checker.heatField(field, targetType)
	case targetType.Kind == value.EncoderKind && name == "width":
		return value.IntType, true
	case targetType.HoldsCells() && (name == "activity" || name == "heat"):
		checker.report(field.Name.Start, field.Name.End, "%s reads a volume or space as it runs, and they don't run yet: "+
			"activity and heat come with the engine", name)
	case targetType.Kind == value.SpaceKind:
		checker.report(field.Name.Start, field.Name.End, "a Space has no field called %s: so far it has size and capacity", name)
	case targetType.HoldsCells() || targetType.Kind == value.CellSetKind || targetType.Kind == value.PaletteKind:
		checker.report(field.Name.Start, field.Name.End, "a %s has no field called %s: so far it has size", kindName(targetType), name)
	default:
		checker.report(field.Name.Start, field.Name.End, "%s values have no fields", targetType)
	}
	return value.NoType, false
}

// kindName is a type's name without its parameter: CellSet for CellSet[fruit].
func kindName(valueType value.Type) string {
	return strings.SplitN(valueType.String(), "[", 2)[0]
}

func (checker *checker) call(call *syntax.Call, in *scope) (value.Type, bool) {
	callee := call.Callee
	switch callee.Text {
	case "Ratio":
		return checker.ratio(call, in)
	case "Volume":
		return checker.volume(call, in)
	case "Space":
		return checker.space(call, in)
	case "Palette":
		return checker.palette(call, in)
	case "Encoder":
		return checker.encoder(call, in)
	case "Assembly":
		checker.reportAt(call, "an assembly is structure written into a volume, not a value made by calling: "+
			"write it, as in write fruit using words <\"apple\", \"red\">")
		return value.NoType, false
	case "complete", "touch":
		return checker.ask(call, in)
	}
	found, known := checker.functions[callee.Text]
	switch {
	case !known && laterTypes[callee.Text] != "":
		checker.report(callee.Start, callee.End, "%s is part of AMP, but %s built yet", callee.Text, laterTypes[callee.Text])
		return value.NoType, false
	case !known && callee.Kind == syntax.TypeName:
		checker.report(callee.Start, callee.End, "there is no type called %s to make: so far there are Ratio(top, bottom), "+
			"Volume(size:, density:), Space(shape:, capacity:, density:), Palette(\"...\") and Encoder(split:, cells:, labels:)", callee.Text)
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
		if index < len(parameters) && found.parameters[index].HoldsCells() {
			if reference, isName := unwrap(argument.Value).(*syntax.NameRef); isName {
				given[parameters[index].Name.Text] = reference.Name.Text
			}
		}
	}
	standIn := func(parameterType value.Type) (value.Type, bool) {
		if !parameterType.BelongsToHolder() {
			return parameterType, true
		}
		volume, known := given[parameterType.Volume]
		parameterType.Volume = volume
		return parameterType, known
	}
	// A volume given to a parameter marked mut is written to by the function,
	// so it must be one that may be written to here.
	for index, argument := range call.Arguments {
		if index >= len(parameters) || !found.changes[index] {
			continue
		}
		if reference, isName := unwrap(argument.Value).(*syntax.NameRef); isName {
			if holder := in.visible[reference.Name.Text]; holder.valueType.HoldsCells() && !holder.writable {
				if in.test != nil {
					checker.reportAt(argument.Value, "%s writes to %s (its parameter %s is marked mut), but a test only reads the "+
						"program's volumes: give it a volume the test makes itself", callee.Text, reference.Name.Text,
						parameters[index].Name.Text)
				} else {
					checker.reportAt(argument.Value, "%s writes to %s (its parameter %s is marked mut), so %s must be one %s may write to: "+
						"mark it mut in %s's parameters", callee.Text, reference.Name.Text, parameters[index].Name.Text,
						reference.Name.Text, in.function.Name.Text, in.function.Name.Text)
				}
				ok = false
			}
		}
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
		case expected.HoldsCells() && argumentType == expected && given[parameters[index].Name.Text] == "":
			checker.reportAt(argument.Value, "pass a %s to %s by its name: declare it with let first, "+
				"so that its cell sets have something to name", strings.ToLower(expected.String()), callee.Text)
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
	case *syntax.Range:
		return isConstant(expr.Low, in) && isConstant(expr.High, in)
	case *syntax.List:
		for _, element := range expr.Elements {
			if !isConstant(element, in) {
				return false
			}
		}
		return true
	case *syntax.Cells:
		// An encoder's label, words{"red"}, is constant when the encoder is.
		// Cells of a volume or space never are: they belong to the substrate.
		found := in.visible[expr.Volume.Text]
		if !found.isConst || found.valueType.Kind != value.EncoderKind {
			return false
		}
		for _, element := range expr.Elements {
			if !isConstant(element, in) {
				return false
			}
		}
		return true
	case *syntax.Method:
		if !isConstant(expr.Target, in) {
			return false
		}
		for _, argument := range expr.Arguments {
			if !isConstant(argument.Value, in) {
				return false
			}
		}
		return true
	case *syntax.Index:
		return isConstant(expr.Target, in) && isConstant(expr.Position, in)
	case *syntax.Field:
		return isConstant(expr.Target, in)
	case *syntax.Call:
		if expr.Callee.Text != "Ratio" && expr.Callee.Text != "Palette" && expr.Callee.Text != "Encoder" {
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

// sized stands in for a volume or space of a known number of cells, to check
// encodings against it before running.
type sized struct {
	name  string
	cells int
}

func (holder *sized) Type() value.Type   { return value.NoType }
func (holder *sized) Show() string       { return holder.name }
func (holder *sized) HolderName() string { return holder.name }
func (holder *sized) CellCount() int     { return holder.cells }

// encodingsOf gives the encodings an encoding or a list of them holds.
func encodingsOf(known value.Value) []value.Encoding {
	switch known := known.(type) {
	case value.Encoding:
		return []value.Encoding{known}
	case value.List:
		var encodings []value.Encoding
		for _, item := range known.Items {
			encodings = append(encodings, item.(value.Encoding))
		}
		return encodings
	}
	return nil
}

// evalConstant works out a constant expression with the constants known so far.
func evalConstant(expr syntax.Expr, checker *checker) (value.Value, *source.Problem) {
	return eval.Expr(expr, eval.Scope{Values: checker.constants})
}

// resultsUsed reports results kept in a let and never used again: a result
// must be used (chapter 8.4), or its answer, heat and ties are silently dropped.
func (checker *checker) resultsUsed(declarations []*syntax.Declaration, in *scope) bool {
	ok := true
	for _, declaration := range declarations {
		if found := in.visible[declaration.Name.Text]; found.valueType.Kind == value.ResultKind && in.uses[declaration.Name.Text] == 0 {
			checker.report(declaration.Name.Start, declaration.Name.End, "%s is a result that is never used: its answer, "+
				"heat and ties would be dropped. Examine it, return it or pass it on", declaration.Name.Text)
			ok = false
		}
	}
	return ok
}
