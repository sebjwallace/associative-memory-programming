package syntax

import (
	"fmt"

	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"unicode"
	"unicode/utf8"
)

// Lex reads the whole source and returns its tokens, ending with EndOfFile,
// and every error it found. It never stops at the first error: text it cannot
// read becomes an Invalid token and reading carries on, so a tool can still
// show the rest of the file.
func Lex(text string) ([]Token, []source.Problem) {
	lexer := &lexer{source: text, pos: Pos{Offset: 0, Line: 1, Col: 1}}
	for {
		token := lexer.next()
		lexer.tokens = append(lexer.tokens, token)
		if token.Kind == EndOfFile {
			return lexer.tokens, lexer.errors
		}
	}
}

type lexer struct {
	source string
	pos    Pos
	tokens []Token
	errors []source.Problem
}

// peek returns the character at the current position plus ahead characters,
// or -1 past the end of the source.
func (lexer *lexer) peek(ahead int) rune {
	offset := lexer.pos.Offset
	for ; ahead > 0; ahead-- {
		if offset >= len(lexer.source) {
			return -1
		}
		_, width := utf8.DecodeRuneInString(lexer.source[offset:])
		offset += width
	}
	if offset >= len(lexer.source) {
		return -1
	}
	character, _ := utf8.DecodeRuneInString(lexer.source[offset:])
	return character
}

func (lexer *lexer) advance() rune {
	character, width := utf8.DecodeRuneInString(lexer.source[lexer.pos.Offset:])
	lexer.pos.Offset += width
	if character == '\n' {
		lexer.pos.Line++
		lexer.pos.Col = 1
	} else {
		lexer.pos.Col++
	}
	return character
}

func (lexer *lexer) atEnd() bool {
	return lexer.pos.Offset >= len(lexer.source)
}

func (lexer *lexer) tokenFrom(kind Kind, start Pos) Token {
	return Token{Kind: kind, Text: lexer.source[start.Offset:lexer.pos.Offset], Start: start, End: lexer.pos}
}

func (lexer *lexer) fail(start Pos, message string) Token {
	lexer.errors = append(lexer.errors, source.Problem{Stage: source.Lexing, Start: start, End: lexer.pos, Message: message})
	return lexer.tokenFrom(Invalid, start)
}

func (lexer *lexer) skipSpace() {
	for !lexer.atEnd() {
		switch lexer.peek(0) {
		case ' ', '\t', '\r', '\n':
			lexer.advance()
		default:
			return
		}
	}
}

func (lexer *lexer) next() Token {
	lexer.skipSpace()
	start := lexer.pos
	if lexer.atEnd() {
		return Token{Kind: EndOfFile, Start: start, End: start}
	}

	character := lexer.peek(0)
	switch {
	case character == '/' && lexer.peek(1) == '/':
		for !lexer.atEnd() && lexer.peek(0) != '\n' {
			lexer.advance()
		}
		return lexer.tokenFrom(Comment, start)
	case isLetter(character):
		return lexer.word(start)
	case isDigit(character):
		return lexer.number(start)
	case character == '"':
		return lexer.text(start)
	case character == '_':
		lexer.word(start)
		return lexer.fail(start, "a name must start with a letter, not an underscore")
	}
	return lexer.punctuation(start)
}

func (lexer *lexer) word(start Pos) Token {
	for isLetter(lexer.peek(0)) || isDigit(lexer.peek(0)) || lexer.peek(0) == '_' {
		lexer.advance()
	}
	token := lexer.tokenFrom(Name, start)
	switch {
	case token.Text == "true" || token.Text == "false":
		token.Kind = BoolLit
	case Keywords[token.Text]:
		token.Kind = Keyword
	case isUpper(rune(token.Text[0])):
		token.Kind = TypeName
	}
	return token
}

func (lexer *lexer) number(start Pos) Token {
	for isDigit(lexer.peek(0)) {
		lexer.advance()
	}
	switch next := lexer.peek(0); {
	case next == '%':
		lexer.advance()
		return lexer.tokenFrom(RatioLit, start)
	case next == '.' && isDigit(lexer.peek(1)):
		lexer.advance()
		for isDigit(lexer.peek(0)) {
			lexer.advance()
		}
		if lexer.peek(0) == '%' {
			lexer.advance()
		}
		return lexer.fail(start, "AMP has no decimal numbers, so every value stays exact: "+
			"write a ratio instead, such as Ratio(5, 2) or 25%")
	case isLetter(next) || next == '_':
		for isLetter(lexer.peek(0)) || isDigit(lexer.peek(0)) || lexer.peek(0) == '_' {
			lexer.advance()
		}
		return lexer.fail(start, fmt.Sprintf("%q runs a number into a name: put a space between them, "+
			"or if it is a name, start it with a letter", lexer.source[start.Offset:lexer.pos.Offset]))
	}
	return lexer.tokenFrom(IntLit, start)
}

func (lexer *lexer) text(start Pos) Token {
	lexer.advance() // the opening quote
	for {
		if lexer.atEnd() || lexer.peek(0) == '\n' {
			return lexer.fail(start, `this text is never closed: end it with a " on the same line`)
		}
		if lexer.advance() == '"' {
			return lexer.tokenFrom(TextLit, start)
		}
	}
}

var singlePunctuation = map[rune]Kind{
	'(': LeftParen, ')': RightParen, '{': LeftBrace, '}': RightBrace,
	'[': LeftBracket, ']': RightBracket, ',': Comma, ':': Colon, '.': Dot,
	'+': Plus, '*': Star, '/': Slash, '&': Ampersand, '^': Caret,
	'<': Less, '>': Greater, '=': Assign, '-': Minus,
}

var pairedPunctuation = map[string]Kind{
	"<=": LessEqual, ">=": GreaterEqual, "==": Equal, "!=": NotEqual, "->": Arrow,
}

func (lexer *lexer) punctuation(start Pos) Token {
	first, second := lexer.peek(0), lexer.peek(1)
	if second >= 0 {
		if kind, known := pairedPunctuation[string([]rune{first, second})]; known {
			lexer.advance()
			lexer.advance()
			return lexer.tokenFrom(kind, start)
		}
	}
	lexer.advance()
	if kind, known := singlePunctuation[first]; known {
		return lexer.tokenFrom(kind, start)
	}
	switch first {
	case '%':
		return lexer.fail(start, "a % must come straight after a number, as in 2%")
	case '!':
		return lexer.fail(start, "! is only used in != (not equal)")
	}
	if unicode.IsLetter(first) {
		return lexer.fail(start, fmt.Sprintf("%q can't be used in a name: names use the letters a to z, "+
			"digits and underscores (any characters can go inside text, in quotes)", first))
	}
	return lexer.fail(start, fmt.Sprintf("%q is not part of AMP", first))
}

func isLetter(character rune) bool {
	return (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
}

func isUpper(character rune) bool {
	return character >= 'A' && character <= 'Z'
}

func isDigit(character rune) bool {
	return character >= '0' && character <= '9'
}
