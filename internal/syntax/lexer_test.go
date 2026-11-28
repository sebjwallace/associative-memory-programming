package syntax

import (
	"strings"
	"testing"
)

type expectedToken struct {
	kind Kind
	text string
}

func lexKinds(t *testing.T, source string) []expectedToken {
	t.Helper()
	tokens, errors := Lex(source)
	if len(errors) > 0 {
		t.Fatalf("unexpected errors lexing %q: %v", source, errors)
	}
	var found []expectedToken
	for _, token := range tokens {
		found = append(found, expectedToken{token.Kind, token.Text})
	}
	return found
}

func checkTokens(t *testing.T, source string, expected []expectedToken) {
	t.Helper()
	found := lexKinds(t, source)
	expected = append(expected, expectedToken{EndOfFile, ""})
	if len(found) != len(expected) {
		t.Fatalf("lexing %q: got %d tokens %v, expected %d %v", source, len(found), found, len(expected), expected)
	}
	for index := range expected {
		if found[index] != expected[index] {
			t.Errorf("lexing %q, token %d: got %v %q, expected %v %q", source, index+1,
				found[index].kind, found[index].text, expected[index].kind, expected[index].text)
		}
	}
}

func TestLetWithVolume(t *testing.T) {
	checkTokens(t, `let fruit: Volume = Volume(size: 64, density: 2% to 10%)   // 64 cells`, []expectedToken{
		{Keyword, "let"}, {Name, "fruit"}, {Colon, ":"}, {TypeName, "Volume"}, {Assign, "="},
		{TypeName, "Volume"}, {LeftParen, "("}, {Name, "size"}, {Colon, ":"}, {IntLit, "64"}, {Comma, ","},
		{Name, "density"}, {Colon, ":"}, {RatioLit, "2%"}, {Keyword, "to"}, {RatioLit, "10%"}, {RightParen, ")"},
		{Comment, "// 64 cells"},
	})
}

func TestCellSetAndEncoder(t *testing.T) {
	checkTokens(t, `let apple_cue: CellSet[fruit] = fruit{words{"apple"}}`, []expectedToken{
		{Keyword, "let"}, {Name, "apple_cue"}, {Colon, ":"}, {TypeName, "CellSet"}, {LeftBracket, "["},
		{Name, "fruit"}, {RightBracket, "]"}, {Assign, "="}, {Name, "fruit"}, {LeftBrace, "{"}, {Name, "words"},
		{LeftBrace, "{"}, {TextLit, `"apple"`}, {RightBrace, "}"}, {RightBrace, "}"},
	})
}

func TestFunctionSignatureAndAssembly(t *testing.T) {
	checkTokens(t, `fn find(fruit: mut Volume) -> Bool { return true != false }`, []expectedToken{
		{Keyword, "fn"}, {Name, "find"}, {LeftParen, "("}, {Name, "fruit"}, {Colon, ":"}, {Keyword, "mut"},
		{TypeName, "Volume"}, {RightParen, ")"}, {Arrow, "->"}, {TypeName, "Bool"}, {LeftBrace, "{"},
		{Keyword, "return"}, {BoolLit, "true"}, {NotEqual, "!="}, {BoolLit, "false"}, {RightBrace, "}"},
	})
	checkTokens(t, `<"apple", "red"> fixed`, []expectedToken{
		{Less, "<"}, {TextLit, `"apple"`}, {Comma, ","}, {TextLit, `"red"`}, {Greater, ">"}, {Keyword, "fixed"},
	})
}

func TestOperators(t *testing.T) {
	checkTokens(t, `+ - * / & ^ == != < <= > >= = . ->`, []expectedToken{
		{Plus, "+"}, {Minus, "-"}, {Star, "*"}, {Slash, "/"}, {Ampersand, "&"}, {Caret, "^"},
		{Equal, "=="}, {NotEqual, "!="}, {Less, "<"}, {LessEqual, "<="}, {Greater, ">"},
		{GreaterEqual, ">="}, {Assign, "="}, {Dot, "."}, {Arrow, "->"},
	})
}

func TestTextMayHoldAnyCharacters(t *testing.T) {
	checkTokens(t, `"pomme rouge, sucrée // not a comment"`, []expectedToken{
		{TextLit, `"pomme rouge, sucrée // not a comment"`},
	})
}

func TestPositionsCountLinesAndCharacters(t *testing.T) {
	tokens, _ := Lex("// sucrée\nlet  é_name\n  fruit")
	// "fruit" is on line 3, after two spaces.
	fruit := tokens[len(tokens)-2]
	if fruit.Text != "fruit" || fruit.Start.Line != 3 || fruit.Start.Col != 3 || fruit.End.Col != 8 {
		t.Errorf("fruit token at %+v to %+v", fruit.Start, fruit.End)
	}
	comment := tokens[0]
	if comment.End.Col != 10 { // "// sucrée" is 9 characters, though more bytes
		t.Errorf("comment should end at column 10 (characters, not bytes), got %d", comment.End.Col)
	}
}

func TestErrorsExplainThemselvesAndLexingContinues(t *testing.T) {
	cases := []struct {
		source  string
		message string
		line    int
		col     int
	}{
		{"let note: Text = \"apple\nlet next: Int = 1", "never closed", 1, 18},
		{"let half: Ratio = 0.5", "no decimal numbers", 1, 19},
		{"let size: Int = 64cells", "runs a number into a name", 1, 17},
		{"let share: Ratio = 2 %", "straight after a number", 1, 22},
		{"let _hidden: Int = 1", "start with a letter", 1, 5},
		{"let size: Int = 1 ! 2", "only used in !=", 1, 19},
		{"let size: Int = 1 # 2", "not part of AMP", 1, 19},
		{"let pommé: Int = 1", "can't be used in a name", 1, 9},
	}
	for _, testCase := range cases {
		tokens, errors := Lex(testCase.source)
		if len(errors) != 1 {
			t.Errorf("lexing %q: expected 1 error, got %v", testCase.source, errors)
			continue
		}
		problem := errors[0]
		if !strings.Contains(problem.Message, testCase.message) {
			t.Errorf("lexing %q: message %q should mention %q", testCase.source, problem.Message, testCase.message)
		}
		if problem.Start.Line != testCase.line || problem.Start.Col != testCase.col {
			t.Errorf("lexing %q: error at line %d col %d, expected line %d col %d", testCase.source,
				problem.Start.Line, problem.Start.Col, testCase.line, testCase.col)
		}
		if tokens[len(tokens)-1].Kind != EndOfFile {
			t.Errorf("lexing %q: should always end with EndOfFile", testCase.source)
		}
		if tokens[0].Kind != Keyword {
			t.Errorf("lexing %q: tokens before the error should still be read", testCase.source)
		}
	}
}

func TestUnclosedTextDoesNotSwallowNextLine(t *testing.T) {
	tokens, _ := Lex("\"apple\nlet")
	if tokens[0].Kind != Invalid || tokens[0].Text != `"apple` {
		t.Errorf("unclosed text should be invalid up to the end of its line, got %v %q", tokens[0].Kind, tokens[0].Text)
	}
	if tokens[1].Kind != Keyword || tokens[1].Start.Line != 2 {
		t.Errorf("the next line should lex normally, got %v at line %d", tokens[1].Kind, tokens[1].Start.Line)
	}
}

func TestTokensCoverTheSourceExactly(t *testing.T) {
	source := "const fruit_count: Int = 200 // tuned\nlet half = 0.5 # \"open"
	tokens, _ := Lex(source)
	for _, token := range tokens {
		if source[token.Start.Offset:token.End.Offset] != token.Text {
			t.Errorf("token %v %q does not match the source it claims to cover", token.Kind, token.Text)
		}
	}
}
