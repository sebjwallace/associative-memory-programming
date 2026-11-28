package check

import (
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// Encoders, encodings and the lists they come in (chapter 6).

const encoderExample = `Encoder(split: "word", cells: 1, labels: "apple red sweet")`

// encoder checks Encoder(split: "word", cells: 1, labels: "apple red sweet").
func (checker *checker) encoder(call *syntax.Call, in *scope) (value.Type, bool) {
	if !checker.labelled(call, encoderExample, []string{"split"}, []string{"cells"}, []string{"labels"}) {
		return value.NoType, false
	}
	ok := checker.want(call.Arguments[0].Value, in, value.TextType, `an encoder splits its input by "word" or by "character"`)
	ok = checker.want(call.Arguments[1].Value, in, value.IntType, "an encoder gives each label so many cells") && ok
	ok = checker.want(call.Arguments[2].Value, in, value.TextType, "an encoder's labels are written as text, split as its input is") && ok
	if ok {
		if _, problem := checker.constantOrProblem(call, in); problem != nil {
			checker.reportAt(call, "%s", problem.Message)
			ok = false
		}
	}
	return value.EncoderType, ok
}

// label checks words{"red"}: the encoding an encoder gives a label.
func (checker *checker) label(cells *syntax.Cells, in *scope) (value.Type, bool) {
	encoder := cells.Volume.Text
	if len(cells.Elements) != 1 {
		checker.reportAt(cells, `{ } after an encoder gives the encoding of one label, in quotes, as in %s{"red"}`, encoder)
		return value.NoType, false
	}
	if !checker.want(cells.Elements[0], in, value.TextType, "a label is text, in quotes") {
		return value.NoType, false
	}
	if _, problem := checker.constantOrProblem(cells, in); problem != nil {
		checker.reportAt(cells.Elements[0], "%s", problem.Message)
		return value.NoType, false
	}
	return value.EncodingType, true
}

// encode checks words.encode(text): a list of encodings, one for each step of
// the text.
func (checker *checker) encode(method *syntax.Method, in *scope) (value.Type, bool) {
	if len(method.Arguments) != 1 || method.Arguments[0].Label != nil {
		checker.reportAt(method, ".encode takes one text, unlabelled, as in words.encode(\"apple red sweet\")")
		return value.NoType, false
	}
	if !checker.want(method.Arguments[0].Value, in, value.TextType, ".encode encodes text") {
		return value.NoType, false
	}
	if _, problem := checker.constantOrProblem(method, in); problem != nil {
		checker.reportAt(method.Arguments[0].Value, "%s", problem.Message)
		return value.NoType, false
	}
	return value.ListType(value.EncodingType), true
}

// lay checks page.lay(encodings, x, y): encodings laid into a space, a step to
// a point, from the coordinates given along the first dimension.
func (checker *checker) lay(method *syntax.Method, in *scope, spaceName string, known *value.Space) bool {
	if len(method.Arguments) < 2 {
		checker.reportAt(method, ".lay takes encodings and the coordinates of the first point, as in %s.lay(letters.encode(\"apple\"), 1, 1)",
			spaceName)
		return false
	}
	ok := checker.want(method.Arguments[0].Value, in, value.ListType(value.EncodingType), ".lay lays a list of encodings")
	at := &syntax.Method{Target: method.Target, Dot: method.Dot, Name: method.Name, Arguments: method.Arguments[1:], Close: method.Close}
	ok = checker.coordinates(at, in, spaceName, known) && ok
	if !ok || known == nil {
		return ok
	}
	// With the space known before running, and the encodings and coordinates
	// constant, the laying itself can be checked now.
	encodings, constant := checker.constant(method.Arguments[0].Value, in)
	var coordinates []value.Int
	for _, argument := range method.Arguments[1:] {
		coordinate, isConstant := checker.constant(argument.Value, in)
		if !isConstant {
			return true
		}
		coordinates = append(coordinates, coordinate.(value.Int))
	}
	if !constant {
		return true
	}
	named := *known
	named.Name = spaceName
	if _, problem := named.Lay(encodings.(value.List), coordinates); problem != nil {
		checker.reportAt(method, "%s", problem.Error())
		return false
	}
	return true
}

// index checks apple_line[1]: one item of a list, by its position from 1.
func (checker *checker) index(index *syntax.Index, in *scope) (value.Type, bool) {
	listType, ok := checker.expr(index.Target, in)
	positionOK := checker.want(index.Position, in, value.IntType, "an item is picked by its position, counted from 1")
	if !ok || !positionOK {
		return value.NoType, false
	}
	if listType.Kind != value.ListKind {
		checker.reportAt(index.Target, "[ ] picks an item from a list, but this is %s", listType.Describe())
		return value.NoType, false
	}
	if _, problem := checker.constantOrProblem(index, in); problem != nil {
		checker.reportAt(index.Position, "%s", problem.Message)
		return value.NoType, false
	}
	return listType.Item(), true
}

// listType reads List[Encoding]: a list of items of one type.
func (checker *checker) listType(typeExpr *syntax.TypeExpr, in *scope) (value.Type, bool) {
	if len(typeExpr.Parameters) != 1 {
		checker.report(typeExpr.Start(), typeExpr.End(), "a List holds items of one type, written in brackets: List[Encoding]")
		return value.NoType, false
	}
	item := typeExpr.Parameters[0]
	of, ok := checker.typeExpr(item, in)
	if !ok {
		return value.NoType, false
	}
	if of.HoldsCells() || of.Kind == value.ListKind {
		checker.report(item.Start(), item.End(), "a List can't hold %ss yet: each is part of the substrate, or a list itself", of)
		return value.NoType, false
	}
	return value.ListType(of), true
}

// constantOrProblem works out an expression before running, when it is made
// only from constants, and gives the problem that stops it, if there is one.
// Anything not constant is checked when the program runs.
func (checker *checker) constantOrProblem(expr syntax.Expr, in *scope) (value.Value, *problemText) {
	if !isConstant(expr, in) {
		return nil, nil
	}
	worked, problem := evalConstant(expr, checker)
	if problem != nil {
		return nil, &problemText{problem.Message}
	}
	return worked, nil
}

type problemText struct{ Message string }
