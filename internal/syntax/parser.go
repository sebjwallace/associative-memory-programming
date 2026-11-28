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
		if declaration := parser.topLevel(); declaration != nil {
			file.Declarations = append(file.Declarations, declaration)
		}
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

func (parser *parser) topLevel() (declaration *Declaration) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if _, isFailure := recovered.(failure); !isFailure {
				panic(recovered)
			}
			declaration = nil
			parser.skipToNextDeclaration()
		}
	}()

	start := parser.peek()
	switch {
	case start.Kind == Keyword && (start.Text == "let" || start.Text == "const"):
		return parser.declaration()
	case start.Kind == Keyword && (start.Text == "fn" || start.Text == "test"):
		parser.fail(start, fmt.Sprintf("%s isn't built yet: so far a program can only declare values with let and const", start.Text))
	}
	parser.fail(start, "expected a declaration (let or const), but found "+describe(start))
	return nil
}

// skipToNextDeclaration passes over the rest of something that couldn't be
// read, including any braces it opened.
func (parser *parser) skipToNextDeclaration() {
	parser.advance()
	depth := 0
	for parser.peek().Kind != EndOfFile {
		token := parser.peek()
		switch token.Kind {
		case LeftBrace:
			depth++
		case RightBrace:
			depth = max(0, depth-1)
		}
		if depth == 0 && startsDeclaration(token) {
			return
		}
		parser.advance()
	}
}

func (parser *parser) declaration() *Declaration {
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

	if next := parser.peek(); next.Kind != EndOfFile && !startsDeclaration(next) {
		parser.fail(next, fmt.Sprintf("the value of %s should end here, but %s follows%s", name.Text, describe(next), notYet(next)))
	}
	return &Declaration{Keyword: keyword, Name: name, Type: typeExpr, Value: value}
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
