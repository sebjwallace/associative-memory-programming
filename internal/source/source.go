// Package source holds what every stage of reading and running AMP shares:
// places in source text, and problems found there.
package source

import (
	"fmt"
	"sort"
)

// Pos is a place in source text. Line and Col count from 1; Col counts
// characters (runes), not bytes. Offset is the byte offset from the start.
type Pos struct {
	Offset int
	Line   int
	Col    int
}

// String gives a place as it is written in messages: line 3, col 12.
func (pos Pos) String() string { return fmt.Sprintf("line %d, col %d", pos.Line, pos.Col) }

// Stage says which part of AMP found a problem.
type Stage int

const (
	Lexing     Stage = iota // reading characters into tokens
	Parsing                 // reading tokens into declarations and expressions
	Checking                // types and names, before anything runs
	Evaluating              // working out a value
)

func (stage Stage) String() string {
	switch stage {
	case Lexing:
		return "lexing"
	case Parsing:
		return "parsing"
	case Checking:
		return "checking"
	}
	return "evaluating"
}

// Problem is something wrong in a program, explained in plain words (chapter
// 12): what failed, where, and why.
type Problem struct {
	Stage   Stage
	Start   Pos
	End     Pos
	Message string
}

func (problem Problem) Error() string {
	return problem.Describe()
}

// Describe gives the problem with its place, as "line 3, col 12: ...".
func (problem Problem) Describe() string {
	return fmt.Sprintf("line %d, col %d: %s", problem.Start.Line, problem.Start.Col, problem.Message)
}

// InOrder sorts problems by where they start in the file, so they read top to
// bottom whichever stage found them.
func InOrder(problems []Problem) []Problem {
	sort.SliceStable(problems, func(first, second int) bool {
		return problems[first].Start.Offset < problems[second].Start.Offset
	})
	return problems
}
