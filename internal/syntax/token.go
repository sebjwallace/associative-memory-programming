// Package syntax turns AMP source text into tokens and then into a syntax
// tree. It is shared by everything that reads AMP: the interpreter, AMX and AMT.
package syntax

import "github.com/sebjwallace/associative-memory-programming/internal/source"

// Pos is a place in source text.
type Pos = source.Pos

// Kind says what a token is.
type Kind int

const (
	Invalid Kind = iota // text the lexer could not read; an Error explains it

	Comment  // // to the end of the line
	Name     // a value, variable, function or parameter: lowercase_with_underscores
	TypeName // a type: PascalCase
	Keyword  // a reserved word (chapter 2.3), other than true and false

	IntLit   // 64
	RatioLit // 2%
	TextLit  // "apple red sweet"
	BoolLit  // true, false

	LeftParen    // (
	RightParen   // )
	LeftBrace    // {
	RightBrace   // }
	LeftBracket  // [
	RightBracket // ]
	Less         // <  (an assembly opens, or less-than between numbers)
	Greater      // >  (an assembly closes, or greater-than between numbers)
	LessEqual    // <=
	GreaterEqual // >=
	Equal        // ==
	NotEqual     // !=
	Assign       // =
	Arrow        // ->
	Comma        // ,
	Colon        // :
	Dot          // .
	Plus         // +
	Minus        // -
	Star         // *
	Slash        // /
	Ampersand    // &
	Caret        // ^

	EndOfFile
)

var kindNames = map[Kind]string{
	Invalid:      "invalid",
	Comment:      "comment",
	Name:         "name",
	TypeName:     "type_name",
	Keyword:      "keyword",
	IntLit:       "int",
	RatioLit:     "ratio",
	TextLit:      "text",
	BoolLit:      "bool",
	LeftParen:    "left_paren",
	RightParen:   "right_paren",
	LeftBrace:    "left_brace",
	RightBrace:   "right_brace",
	LeftBracket:  "left_bracket",
	RightBracket: "right_bracket",
	Less:         "less",
	Greater:      "greater",
	LessEqual:    "less_equal",
	GreaterEqual: "greater_equal",
	Equal:        "equal",
	NotEqual:     "not_equal",
	Assign:       "assign",
	Arrow:        "arrow",
	Comma:        "comma",
	Colon:        "colon",
	Dot:          "dot",
	Plus:         "plus",
	Minus:        "minus",
	Star:         "star",
	Slash:        "slash",
	Ampersand:    "ampersand",
	Caret:        "caret",
	EndOfFile:    "end_of_file",
}

// String gives the kind's name as AMX reports it, such as "ratio" or "left_brace".
func (kind Kind) String() string {
	if name, known := kindNames[kind]; known {
		return name
	}
	return "unknown"
}

// IsPunctuation reports whether the kind is a bracket, operator or separator.
func (kind Kind) IsPunctuation() bool {
	return kind >= LeftParen && kind <= Caret
}

// Keywords are the words reserved so far (chapter 2.3). true and false are
// reserved too, but they are Bool literals, so they are lexed as BoolLit.
var Keywords = map[string]bool{
	"let": true, "const": true, "fn": true, "return": true,
	"fixed": true, "write": true, "using": true, "mut": true,
	"defer": true, "match": true, "test": true, "expect": true,
	"requires": true, "ensures": true, "to": true, "in": true,
}

// Token is one piece of source text. Text is exactly the source it covers,
// from Start up to (not including) End.
type Token struct {
	Kind  Kind
	Text  string
	Start Pos
	End   Pos
}
