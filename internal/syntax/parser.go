package syntax

import (
	"fmt"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
)

// Parse reads tokens (from Lex) into a File. Like the lexer it never stops at
// the first problem: a declaration it cannot read is reported and skipped, and
// reading carries on at the next declaration.
func Parse(tokens []Token) (*File, []source.Problem) {
	parser := &parser{}
	for _, token := range tokens {
		// Comments explain code to people; they take no part in its meaning.
		// Invalid tokens were already reported by the lexer.
		if token.Kind != Comment {
			parser.tokens = append(parser.tokens, token)
		}
	}
	file := &File{}
	for parser.peek().Kind != EndOfFile {
		parser.topLevel(file)
	}
	return file, parser.problems
}

// LexAndParse reads source text into a File, with every problem from both.
func LexAndParse(text string) (*File, []source.Problem) {
	tokens, lexProblems := Lex(text)
	file, parseProblems := Parse(tokens)
	return file, append(lexProblems, parseProblems...)
}

type parser struct {
	tokens   []Token
	current  int
	problems []source.Problem
}

// failure stops reading the current declaration; topLevel recovers from it.
type failure struct{}

func (parser *parser) peek() Token { return parser.tokens[parser.current] }

func (parser *parser) advance() Token {
	token := parser.tokens[parser.current]
	if token.Kind != EndOfFile {
		parser.current++
	}
	return token
}

func (parser *parser) fail(token Token, message string) {
	parser.problems = append(parser.problems, source.Problem{
		Stage: source.Parsing, Start: token.Start, End: token.End, Message: message,
	})
	panic(failure{})
}

func (parser *parser) expect(kind Kind, message string) Token {
	if parser.peek().Kind != kind {
		parser.fail(parser.peek(), message+", but found "+describe(parser.peek())+notYet(parser.peek()))
	}
	return parser.advance()
}

// startsDeclaration reports whether a token begins something at the top of a
// file, which is where reading resumes after a problem.
func startsDeclaration(token Token) bool {
	if token.Kind != Keyword {
		return false
	}
	switch token.Text {
	case "let", "const", "fn", "test", "expect":
		return true
	}
	return false
}

// topLevel reads one declaration or function into the file. If it can't be
// read, the problem is reported and reading moves on past it.
func (parser *parser) topLevel(file *File) {
	startIndex := parser.current
	defer func() {
		if recovered := recover(); recovered != nil {
			if _, isFailure := recovered.(failure); !isFailure {
				panic(recovered)
			}
			parser.skipPast(startIndex)
		}
	}()

	start := parser.peek()
	switch {
	case start.Kind == Keyword && (start.Text == "let" || start.Text == "const"):
		file.Declarations = append(file.Declarations, parser.declaration(false))
		return
	case start.Kind == Keyword && start.Text == "fn":
		file.Functions = append(file.Functions, parser.function())
		return
	case start.Kind == Keyword && start.Text == "test":
		file.Tests = append(file.Tests, parser.test())
		return
	case start.Kind == Keyword && start.Text == "expect":
		parser.fail(start, "expect states what a test checks, so it belongs inside a test: test \"...\" { expect ... }")
	}
	parser.fail(start, "expected a declaration (let, const or fn) or a test, but found "+describe(start))
}

// skipPast passes over everything that couldn't be read, from the token at
// startIndex: up to the next declaration, and past any braces it opened, so a
// broken function is skipped whole.
func (parser *parser) skipPast(startIndex int) {
	parser.current = startIndex
	parser.advance()
	depth := 0
	for parser.peek().Kind != EndOfFile {
		token := parser.peek()
		switch {
		case token.Kind == LeftBrace:
			depth++
		case token.Kind == RightBrace && depth > 0:
			depth--
			if depth == 0 {
				parser.advance()
				return
			}
		case depth == 0 && startsDeclaration(token):
			return
		}
		parser.advance()
	}
}

// declaration reads let or const. Inside a block (a function's or a test's
// body), the block's next statement or its closing } may follow.
func (parser *parser) declaration(insideBlock bool) *Declaration {
	keyword := parser.advance()
	name := parser.peek()
	if name.Kind == TypeName {
		parser.fail(name, fmt.Sprintf("%s is written like a type: names of values are lowercase_with_underscores", name.Text))
	}
	parser.expect(Name, fmt.Sprintf("expected a name after %s", keyword.Text))
	parser.expect(Colon, fmt.Sprintf("expected : and then the type of %s, because every value's type is written out", name.Text))
	typeExpr := parser.typeExpr()
	parser.expect(Assign, fmt.Sprintf("expected = and then the value of %s", name.Text))
	value := parser.expression()

	next := parser.peek()
	ends := next.Kind == EndOfFile || startsDeclaration(next)
	if insideBlock {
		ends = next.Kind == RightBrace || (next.Kind == Keyword && (next.Text == "let" || next.Text == "return" || next.Text == "expect"))
	}
	if !ends {
		parser.fail(next, fmt.Sprintf("the value of %s should end here, but %s follows%s", name.Text, describe(next), notYet(next)))
	}
	return &Declaration{Keyword: keyword, Name: name, Type: typeExpr, Value: value}
}

// test reads test "name" { let ... expect ... }.
func (parser *parser) test() *Test {
	test := &Test{Keyword: parser.advance()}
	test.Name = parser.expect(TextLit, `expected the test's name, in quotes, as in test "apple is red" { ... }`)
	parser.expect(LeftBrace, "expected { to begin the test")
	for {
		next := parser.peek()
		switch {
		case next.Kind == Keyword && next.Text == "let":
			test.Body = append(test.Body, Statement{Let: parser.declaration(true)})
		case next.Kind == Keyword && next.Text == "expect":
			expect := &Expect{Keyword: parser.advance(), Value: parser.expression()}
			if after := parser.peek(); after.Kind != RightBrace && !(after.Kind == Keyword && (after.Text == "let" || after.Text == "expect")) {
				parser.fail(after, fmt.Sprintf("what is expected should end here, but %s follows%s", describe(after), notYet(after)))
			}
			test.Body = append(test.Body, Statement{Expect: expect})
		case next.Kind == RightBrace:
			test.Close = parser.advance()
			return test
		case next.Kind == Keyword && next.Text == "const":
			parser.fail(next, "a const belongs at the top of the file: inside a test, use let")
		case next.Kind == Keyword && next.Text == "return":
			parser.fail(next, "a test returns nothing: it states what must hold, with expect")
		default:
			parser.fail(next, "expected let or expect in the test, or } to end it, but found "+describe(next)+notYet(next))
		}
	}
}

func (parser *parser) function() *Function {
	function := &Function{Keyword: parser.advance()}
	name := parser.peek()
	if name.Kind == TypeName {
		parser.fail(name, fmt.Sprintf("%s is written like a type: functions are named as actions, in lowercase_with_underscores", name.Text))
	}
	function.Name = parser.expect(Name, "expected the function's name after fn")
	parser.expect(LeftParen, fmt.Sprintf("expected ( and then the parameters of %s", name.Text))
	for parser.peek().Kind != RightParen {
		parameter := Parameter{}
		parameter.Name = parser.expect(Name, "expected a parameter's name")
		parser.expect(Colon, fmt.Sprintf("expected : and then the type of %s, because every parameter's type is written out", parameter.Name.Text))
		if parser.peek().Kind == Keyword && parser.peek().Text == "mut" {
			marker := parser.advance()
			parameter.Mut = &marker
		}
		parameter.Type = parser.typeExpr()
		function.Parameters = append(function.Parameters, parameter)
		if parser.peek().Kind != Comma {
			break
		}
		parser.advance()
	}
	parser.expect(RightParen, "expected , or ) after a parameter")
	parser.expect(Arrow, fmt.Sprintf("expected -> and then the type %s returns, because every return type is written out", name.Text))
	function.ReturnType = parser.typeExpr()
	parser.expect(LeftBrace, fmt.Sprintf("expected { to begin the body of %s", name.Text))

	for {
		next := parser.peek()
		switch {
		case next.Kind == Keyword && next.Text == "let":
			function.Body = append(function.Body, parser.declaration(true))
			continue
		case next.Kind == Keyword && next.Text == "return":
			function.Return = parser.advance()
			function.Result = parser.expression()
			if after := parser.peek(); after.Kind != RightBrace {
				parser.fail(after, fmt.Sprintf("return ends %s, so nothing can follow it but }, but %s follows%s",
					name.Text, describe(after), notYet(after)))
			}
			function.Close = parser.advance()
			return function
		case next.Kind == Keyword && next.Text == "const":
			parser.fail(next, "a const belongs at the top of the file, where it is known before the program runs: inside a function, use let")
		case next.Kind == RightBrace:
			parser.fail(next, fmt.Sprintf("%s ends without returning a value: its last line should be return, with a %s",
				name.Text, function.ReturnType.Name.Text))
		}
		parser.fail(next, fmt.Sprintf("expected let or return in the body of %s, but found %s%s", name.Text, describe(next), notYet(next)))
	}
}

func (parser *parser) typeExpr() *TypeExpr {
	name := parser.expect(TypeName, "expected a type, such as Int, Ratio, Text or Bool")
	typeExpr := &TypeExpr{Name: name}
	if parser.peek().Kind != LeftBracket {
		return typeExpr
	}
	parser.advance()
	for {
		parameter := parser.peek()
		switch parameter.Kind {
		case TypeName:
			typeExpr.Parameters = append(typeExpr.Parameters, parser.typeExpr())
		case Name:
			typeExpr.Parameters = append(typeExpr.Parameters, &TypeExpr{Name: parser.advance()})
		default:
			parser.fail(parameter, "expected a type's parameter, such as the fruit in CellSet[fruit], but found "+describe(parameter))
		}
		if parser.peek().Kind != Comma {
			break
		}
		parser.advance()
	}
	typeExpr.Close = parser.expect(RightBracket, "expected ] to close the type's parameters")
	return typeExpr
}

// Expressions, from loosest to tightest:
//
//	a range               2% to 10%
//	comparison and in     ==  !=  <  <=  >  >=  in   (two values at a time)
//	adding                +  -  ^
//	multiplying           *  /  &
//	a leading -
//	a field, method, item apple.size, table.at(3, 2), apple_line[1]
//	a single value        3, apple_count, Ratio(1, 3), fruit{3, 7}, [12, 8], ( ... ),
//	                      write fruit <...>
//
// & sits with * and ^ with +, as they do in Go.

func isComparison(token Token) bool {
	switch token.Kind {
	case Equal, NotEqual, Less, LessEqual, Greater, GreaterEqual:
		return true
	}
	return token.Kind == Keyword && token.Text == "in"
}

func isKeyword(token Token, word string) bool {
	return token.Kind == Keyword && token.Text == word
}

func (parser *parser) expression() Expr {
	low := parser.comparison()
	if !isKeyword(parser.peek(), "to") {
		return low
	}
	to := parser.advance()
	high := parser.comparison()
	if next := parser.peek(); isKeyword(next, "to") {
		parser.fail(next, "a range has two ends: write low to high")
	}
	return &Range{Low: low, To: to, High: high}
}

func (parser *parser) comparison() Expr {
	left := parser.additive()
	if !isComparison(parser.peek()) {
		return left
	}
	operator := parser.advance()
	right := parser.additive()
	if next := parser.peek(); isComparison(next) {
		parser.fail(next, "comparisons can't be chained: compare two values at a time")
	}
	return &Binary{Left: left, Operator: operator, Right: right}
}

func (parser *parser) additive() Expr {
	left := parser.multiplicative()
	for kind := parser.peek().Kind; kind == Plus || kind == Minus || kind == Caret; kind = parser.peek().Kind {
		operator := parser.advance()
		left = &Binary{Left: left, Operator: operator, Right: parser.multiplicative()}
	}
	return left
}

func (parser *parser) multiplicative() Expr {
	left := parser.unary()
	for kind := parser.peek().Kind; kind == Star || kind == Slash || kind == Ampersand; kind = parser.peek().Kind {
		operator := parser.advance()
		left = &Binary{Left: left, Operator: operator, Right: parser.unary()}
	}
	return left
}

func (parser *parser) unary() Expr {
	if parser.peek().Kind == Minus {
		operator := parser.advance()
		return &Unary{Operator: operator, Operand: parser.unary()}
	}
	return parser.postfix()
}

// postfix reads a value and what follows it: fields and methods (apple.size,
// words.encode(...)) and items of a list (apple_line[1]).
func (parser *parser) postfix() Expr {
	expr := parser.primary()
	for parser.peek().Kind == Dot || parser.peek().Kind == LeftBracket {
		if parser.peek().Kind == LeftBracket {
			open := parser.advance()
			position := parser.expression()
			close := parser.expect(RightBracket, "expected ] after the position of the item")
			expr = &Index{Target: expr, Open: open, Position: position, Close: close}
			continue
		}
		dot := parser.advance()
		// Any word may name a field, keywords included: apple.fixed.
		name := parser.peek()
		if name.Kind != Name && name.Kind != Keyword {
			parser.fail(name, "expected the name of a field or method after the ., but found "+describe(name))
		}
		parser.advance()
		name.Kind = Name
		if parser.peek().Kind == LeftParen {
			parser.advance()
			arguments := parser.arguments()
			close := parser.expect(RightParen, fmt.Sprintf("expected , or ) in the call to .%s", name.Text))
			expr = &Method{Target: expr, Dot: dot, Name: name, Arguments: arguments, Close: close}
			continue
		}
		expr = &Field{Target: expr, Dot: dot, Name: name}
	}
	return expr
}

func (parser *parser) primary() Expr {
	token := parser.peek()
	switch token.Kind {
	case IntLit, RatioLit, TextLit, BoolLit:
		return &Literal{Token: parser.advance()}
	case Name, TypeName:
		parser.advance()
		if parser.peek().Kind == LeftParen {
			return parser.call(token)
		}
		if parser.peek().Kind == LeftBrace && token.Kind == Name {
			return parser.cells(token)
		}
		if token.Kind == TypeName {
			parser.fail(token, fmt.Sprintf("%s is a type, not a value: to make one, call it, as in %s(...)", token.Text, token.Text))
		}
		return &NameRef{Name: token}
	case Keyword:
		if token.Text == "write" {
			return parser.write()
		}
	case LeftBracket:
		list := &List{Open: parser.advance()}
		for parser.peek().Kind != RightBracket {
			list.Elements = append(list.Elements, parser.expression())
			if parser.peek().Kind != Comma {
				break
			}
			parser.advance()
		}
		list.Close = parser.expect(RightBracket, "expected , or ] in the list")
		return list
	case LeftParen:
		open := parser.advance()
		inner := parser.expression()
		close := parser.expect(RightParen, "expected ) to close the (")
		return &Group{Open: open, Inner: inner, Close: close}
	case Invalid:
		panic(failure{}) // already explained by the lexer; don't explain it twice
	}
	parser.fail(token, "expected a value, but found "+describe(token)+notYet(token))
	return nil
}

// write reads write fruit using words <"apple", "red"> fixed. Inside the
// angle brackets, values are read without comparisons, so that > always ends
// the assembly (chapter 2.6: the two readings of angle brackets never meet).
func (parser *parser) write() Expr {
	write := &Write{Keyword: parser.advance()}
	write.Volume = parser.expect(Name, "expected the name of the volume to write into, after write")
	if next := parser.peek(); next.Kind == Keyword && next.Text == "using" {
		parser.advance()
		encoder := parser.expect(Name, "expected the name of the encoder the labels come from, after using")
		write.Using = &encoder
	}
	write.Open = parser.expect(Less, fmt.Sprintf("expected < and then what the assembly binds, as in write %s <\"apple\", \"red\">",
		write.Volume.Text))
	if parser.peek().Kind == Greater {
		parser.fail(parser.peek(), "an assembly binds cells: put labels, encodings or a cell set between < and >")
	}
	for {
		write.Elements = append(write.Elements, parser.additive())
		if parser.peek().Kind != Comma {
			break
		}
		parser.advance()
	}
	write.Close = parser.expect(Greater, "expected , or > in the assembly (comparisons can't be written inside one)")
	if next := parser.peek(); next.Kind == Keyword && next.Text == "fixed" {
		fixed := parser.advance()
		write.Fixed = &fixed
	}
	return write
}

// cells reads the cells picked from a volume: fruit{3, 7}, or fruit{}.
func (parser *parser) cells(volume Token) Expr {
	cells := &Cells{Volume: volume, Open: parser.advance()}
	for parser.peek().Kind != RightBrace {
		cells.Elements = append(cells.Elements, parser.expression())
		if parser.peek().Kind != Comma {
			break
		}
		parser.advance()
	}
	cells.Close = parser.expect(RightBrace, fmt.Sprintf("expected , or } in the cells of %s", volume.Text))
	return cells
}

func (parser *parser) call(callee Token) Expr {
	parser.advance() // the (
	call := &Call{Callee: callee, Arguments: parser.arguments()}
	call.Close = parser.expect(RightParen, fmt.Sprintf("expected , or ) in the call to %s", callee.Text))
	return call
}

// arguments reads the values passed in a call, up to its closing ), each
// with its label if it has one.
func (parser *parser) arguments() []Argument {
	var arguments []Argument
	for parser.peek().Kind != RightParen {
		var argument Argument
		if parser.peek().Kind == Name && parser.tokens[parser.current+1].Kind == Colon {
			label := parser.advance()
			argument.Label = &label
			parser.advance() // the :
		}
		argument.Value = parser.expression()
		arguments = append(arguments, argument)
		if parser.peek().Kind != Comma {
			break
		}
		parser.advance()
	}
	return arguments
}

// describe names a token for a message: the end of the file, or the text itself.
func describe(token Token) string {
	switch token.Kind {
	case EndOfFile:
		return "the end of the file"
	case TextLit:
		return "the text " + token.Text
	}
	return fmt.Sprintf("%q", token.Text)
}

// notYet explains tokens that belong to parts of AMP not built yet, or that
// can only be used in one place.
func notYet(token Token) string {
	switch {
	case token.Kind == LeftBrace:
		return ": { } picks cells from a volume, written straight after the volume's name, as in fruit{3, 7}"
	case token.Kind == Less:
		return ": an assembly is written with write, as in write fruit <...>"
	case token.Kind == Keyword && token.Text == "fixed":
		return ": fixed comes straight after an assembly's >, as in write fruit <...> fixed"
	case token.Kind == Keyword && token.Text == "using":
		return ": using names an encoder after write and its volume, as in write fruit using words <...>"
	}
	return ""
}
