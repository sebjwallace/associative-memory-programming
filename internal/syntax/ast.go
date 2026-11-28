package syntax

// File is a whole AMP source file: its declarations and functions, each in
// the order written.
type File struct {
	Declarations []*Declaration
	Functions    []*Function
	Tests        []*Test
}

// Test checks the program it sits in (chapter 11): test "name" { ... }. Its
// body declares values with let and states what must hold with expect, in
// any order.
type Test struct {
	Keyword Token
	Name    Token // the test's name, as text in quotes
	Body    []Statement
	Close   Token
}

func (test *Test) Start() Pos { return test.Keyword.Start }
func (test *Test) End() Pos   { return test.Close.End }

// Title gives the test's name without its quotes.
func (test *Test) Title() string { return test.Name.Text[1 : len(test.Name.Text)-1] }

// Statement is one line of a test's body: a let, or an expect.
type Statement struct {
	Let    *Declaration
	Expect *Expect
}

// Expect states what must hold: expect apple_heat == 0.
type Expect struct {
	Keyword Token
	Value   Expr
}

func (expect *Expect) Start() Pos { return expect.Keyword.Start }
func (expect *Expect) End() Pos   { return expect.Value.End() }

// Function is fn name(parameters) -> Type { body }. The body declares values
// with let and ends by returning one.
type Function struct {
	Keyword    Token
	Name       Token
	Parameters []Parameter
	ReturnType *TypeExpr
	Body       []*Declaration
	Return     Token // the return keyword
	Result     Expr  // the value returned
	Close      Token // the closing }
}

func (function *Function) Start() Pos { return function.Keyword.Start }
func (function *Function) End() Pos   { return function.Close.End }

// Parameter is one named, typed value a function is given.
type Parameter struct {
	Name Token
	Mut  *Token // the mut marker, if written
	Type *TypeExpr
}

// Declaration names a value: let name: Type = value, or the same with const.
type Declaration struct {
	Keyword Token // let or const
	Name    Token
	Type    *TypeExpr
	Value   Expr
}

// IsConst reports whether the value must be known before the program runs.
func (declaration *Declaration) IsConst() bool {
	return declaration.Keyword.Text == "const"
}

func (declaration *Declaration) Start() Pos { return declaration.Keyword.Start }
func (declaration *Declaration) End() Pos   { return declaration.Value.End() }

// TypeExpr is a written type: a name, and parameters in square brackets for
// types that have them, as in CellSet[fruit].
type TypeExpr struct {
	Name       Token
	Parameters []*TypeExpr // a parameter is a type, or the name of a volume: List[CellSet[fruit]]
	Close      Token       // the ], when there are parameters
}

func (typeExpr *TypeExpr) Start() Pos { return typeExpr.Name.Start }
func (typeExpr *TypeExpr) End() Pos {
	if len(typeExpr.Parameters) > 0 {
		return typeExpr.Close.End
	}
	return typeExpr.Name.End
}

// Expr is an expression: something that has a value.
type Expr interface {
	Start() Pos
	End() Pos
}

// Literal is a value written out: an Int, Ratio, Text or Bool.
type Literal struct {
	Token Token
}

// NameRef uses a declared value by its name.
type NameRef struct {
	Name Token
}

// Unary is an operator before one value: -size.
type Unary struct {
	Operator Token
	Operand  Expr
}

// Binary is an operator between two values: size * count.
type Binary struct {
	Left     Expr
	Operator Token
	Right    Expr
}

// Group is an expression in parentheses.
type Group struct {
	Open  Token
	Inner Expr
	Close Token
}

// Call calls a function or constructs a value: Ratio(1, 50).
type Call struct {
	Callee    Token
	Arguments []Argument
	Close     Token
}

// Argument is one value passed in a call, with its label if it has one, as in
// size: 64.
type Argument struct {
	Label *Token
	Value Expr
}

// Cells picks cells from a volume by index, written after the volume's name:
// fruit{3, 7}. Empty braces are the empty cell set.
type Cells struct {
	Volume   Token
	Open     Token
	Elements []Expr
	Close    Token
}

// Field reads a field of a value: apple.size.
type Field struct {
	Target Expr
	Dot    Token
	Name   Token
}

// Method calls a method of a value: table.at(3, 2).
type Method struct {
	Target    Expr
	Dot       Token
	Name      Token
	Arguments []Argument
	Close     Token
}

// Write puts structure into a volume and gives the new assembly:
// write fruit using words <"apple", "red", "sweet"> fixed.
type Write struct {
	Keyword  Token // write
	Volume   Token
	Using    *Token // the encoder named for the labels, if one is
	Open     Token  // <
	Elements []Expr // what the assembly binds: labels, encodings, cell sets
	Close    Token  // >
	Fixed    *Token // fixed, if written
}

func (write *Write) Start() Pos { return write.Keyword.Start }
func (write *Write) End() Pos {
	if write.Fixed != nil {
		return write.Fixed.End
	}
	return write.Close.End
}

// Index picks one item of a list, by its position counted from 1: apple_line[1].
type Index struct {
	Target   Expr
	Open     Token
	Position Expr
	Close    Token
}

func (index *Index) Start() Pos { return index.Target.Start() }
func (index *Index) End() Pos   { return index.Close.End }

// List is values written in brackets: [12, 8].
type List struct {
	Open     Token
	Elements []Expr
	Close    Token
}

// Range is the range between two values, made with to: 2% to 10%.
type Range struct {
	Low  Expr
	To   Token
	High Expr
}

func (cells *Cells) Start() Pos     { return cells.Volume.Start }
func (cells *Cells) End() Pos       { return cells.Close.End }
func (field *Field) Start() Pos     { return field.Target.Start() }
func (field *Field) End() Pos       { return field.Name.End }
func (method *Method) Start() Pos   { return method.Target.Start() }
func (method *Method) End() Pos     { return method.Close.End }
func (list *List) Start() Pos       { return list.Open.Start }
func (list *List) End() Pos         { return list.Close.End }
func (spread *Range) Start() Pos    { return spread.Low.Start() }
func (spread *Range) End() Pos      { return spread.High.End() }
func (literal *Literal) Start() Pos { return literal.Token.Start }
func (literal *Literal) End() Pos   { return literal.Token.End }
func (name *NameRef) Start() Pos    { return name.Name.Start }
func (name *NameRef) End() Pos      { return name.Name.End }
func (unary *Unary) Start() Pos     { return unary.Operator.Start }
func (unary *Unary) End() Pos       { return unary.Operand.End() }
func (binary *Binary) Start() Pos   { return binary.Left.Start() }
func (binary *Binary) End() Pos     { return binary.Right.End() }
func (group *Group) Start() Pos     { return group.Open.Start }
func (group *Group) End() Pos       { return group.Close.End }
func (call *Call) Start() Pos       { return call.Callee.Start }
func (call *Call) End() Pos         { return call.Close.End }
