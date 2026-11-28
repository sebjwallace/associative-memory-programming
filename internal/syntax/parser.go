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
	case "let", "const", "fn", "test":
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
		parser.fail(start, "test isn't built yet: so far a program declares values with let and const, and functions with fn")
	}
	parser.fail(start, "expected a declaration (let, const or fn), but found "+describe(start))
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

// declaration reads let or const. Inside a function, the body's next
// statement or its closing } may follow.
func (parser *parser) declaration(insideFunction bool) *Declaration {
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
	if insideFunction {
		ends = next.Kind == RightBrace || (next.Kind == Keyword && (next.Text == "let" || next.Text == "return"))
	}
	if !ends {
		parser.fail(next, fmt.Sprintf("the value of %s should end here, but %s follows%s", name.Text, describe(next), notYet(next)))
	}
	return &Declaration{Keyword: keyword, Name: name, Type: typeExpr, Value: value}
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
		if parameter.Kind != Name && parameter.Kind != TypeName {
			parser.fail(parameter, "expected a type's parameter, such as the fruit in CellSet[fruit], but found "+describe(parameter))
		}
		typeExpr.Parameters = append(typeExpr.Parameters, parser.advance())
		if parser.peek().Kind != Comma {
			break
		}
		parser.advance()
	}
	typeExpr.Close = parser.expect(RightBracket, "expected ] to close the type's parameters")
	return typeExpr
}

// Expressions, from loosest to tightest: comparison, then + and -, then * and
// /, then a leading -, then a single value.

func isComparison(kind Kind) bool {
	switch kind {
	case Equal, NotEqual, Less, LessEqual, Greater, GreaterEqual:
		return true
	}
	return false
}

func (parser *parser) expression() Expr {
	left := parser.additive()
	if !isComparison(parser.peek().Kind) {
		return left
	}
	operator := parser.advance()
	right := parser.additive()
	if next := parser.peek(); isComparison(next.Kind) {
		parser.fail(next, "comparisons can't be chained: compare two values at a time")
	}
	return &Binary{Left: left, Operator: operator, Right: right}
}

func (parser *parser) additive() Expr {
	left := parser.multiplicative()
	for parser.peek().Kind == Plus || parser.peek().Kind == Minus {
		operator := parser.advance()
		left = &Binary{Left: left, Operator: operator, Right: parser.multiplicative()}
	}
	return left
}

func (parser *parser) multiplicative() Expr {
	left := parser.unary()
	for parser.peek().Kind == Star || parser.peek().Kind == Slash {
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
	return parser.primary()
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
		if token.Kind == TypeName {
			parser.fail(token, fmt.Sprintf("%s is a type, not a value: to make one, call it, as in %s(...)", token.Text, token.Text))
		}
		return &NameRef{Name: token}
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

func (parser *parser) call(callee Token) Expr {
	parser.advance() // the (
	call := &Call{Callee: callee}
	for parser.peek().Kind != RightParen {
		var argument Argument
		if parser.peek().Kind == Name && parser.tokens[parser.current+1].Kind == Colon {
			label := parser.advance()
			argument.Label = &label
			parser.advance() // the :
		}
		argument.Value = parser.expression()
		call.Arguments = append(call.Arguments, argument)
		if parser.peek().Kind != Comma {
			break
		}
		parser.advance()
	}
	call.Close = parser.expect(RightParen, fmt.Sprintf("expected , or ) in the call to %s", callee.Text))
	return call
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

// notYet explains tokens that belong to parts of AMP not built yet.
func notYet(token Token) string {
	switch {
	case token.Kind == LeftBrace:
		return ": { } picks cells in a volume or an encoding, which aren't built yet"
	case token.Kind == Ampersand || token.Kind == Caret:
		return fmt.Sprintf(": %s works on cell sets, which aren't built yet", token.Text)
	case token.Kind == Keyword && (token.Text == "to" || token.Text == "in"):
		return fmt.Sprintf(": %s comes with volumes and cell sets, which aren't built yet", token.Text)
	case token.Kind == Dot:
		return ": methods, such as words.encode, come with encoders, which aren't built yet"
	case token.Kind == LeftBracket:
		return ": picking an item from a list comes with List, which isn't built yet"
	case token.Kind == Less:
		return ": assemblies, written <...>, aren't built yet"
	case token.Kind == Keyword && (token.Text == "write" || token.Text == "fixed" || token.Text == "using"):
		return fmt.Sprintf(": %s comes with assemblies, which aren't built yet", token.Text)
	}
	return ""
}
