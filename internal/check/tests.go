package check

import (
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// test checks a test (chapter 11): its lets as a function's are checked, and
// each expect must state something that holds or doesn't, a Bool. A test sees
// what is declared above it, and only reads the program's volumes: it
// examines the program and never changes it.
func (checker *checker) test(test *syntax.Test) bool {
	ok := true
	if earlier, taken := checker.tests[test.Title()]; taken {
		checker.report(test.Name.Start, test.Name.End, "a test called %s is already written, on line %d: each test needs a name of its own",
			test.Name.Text, earlier.Name.Start.Line)
		ok = false
	}
	checker.tests[test.Title()] = test

	in := newScope(nil)
	in.test = test
	for name, entry := range checker.top.visible {
		entry.writable = false
		in.visible[name] = entry
	}
	var lets []*syntax.Declaration
	expects := 0
	for _, statement := range test.Body {
		if statement.Let != nil {
			lets = append(lets, statement.Let)
			if _, taken := in.everywhere[statement.Let.Name.Text]; !taken {
				in.everywhere[statement.Let.Name.Text] = statement.Let.Name
			}
		}
	}
	for _, statement := range test.Body {
		if statement.Let != nil {
			if _, declarationOK := checker.declaration(statement.Let, in); !declarationOK {
				ok = false
			}
			continue
		}
		expects++
		ok = checker.want(statement.Expect.Value, in, value.BoolType, "expect states what must hold") && ok
	}
	if expects == 0 {
		checker.report(test.Keyword.Start, test.Name.End, "test %s checks nothing: say what must hold with expect", test.Name.Text)
		ok = false
	}
	return checker.resultsUsed(lets, in) && ok
}
