package check

import (
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// Asking a volume (chapter 8): complete(fruit, cue) and touch(fruit, cue),
// and the results and heat they give. Asking only reads, so it needs no mut.

// ask checks complete(fruit, cue) and touch(fruit, cue).
func (checker *checker) ask(call *syntax.Call, in *scope) (value.Type, bool) {
	primitive := call.Callee.Text
	if len(call.Arguments) != 2 || call.Arguments[0].Label != nil || call.Arguments[1].Label != nil {
		checker.reportAt(call, "%s takes a volume and a cue, unlabelled, as in %s(fruit, fruit{words{\"red\"}})", primitive, primitive)
		return value.NoType, false
	}
	volumeType, ok := checker.expr(call.Arguments[0].Value, in)
	if !ok {
		return value.NoType, false
	}
	reference, isName := unwrap(call.Arguments[0].Value).(*syntax.NameRef)
	switch {
	case volumeType.Kind == value.SpaceKind:
		checker.reportAt(call.Arguments[0].Value, "%s asks a volume's structure, and spaces hold activity, not structure", primitive)
		return value.NoType, false
	case volumeType.Kind != value.VolumeKind:
		checker.reportAt(call.Arguments[0].Value, "%s asks a volume, but this is %s", primitive, volumeType.Describe())
		return value.NoType, false
	case !isName:
		checker.reportAt(call.Arguments[0].Value, "ask a volume by its name, so the result has a volume to name")
		return value.NoType, false
	}
	volume := reference.Name.Text
	if !checker.want(call.Arguments[1].Value, in, value.CellSetType(volume), "the cue is the cells asked about") {
		return value.NoType, false
	}
	return value.ResultType(volume), true
}

// resultField checks the fields of a result: what it found, what it held
// open, its heat, and what was asked.
func (checker *checker) resultField(field *syntax.Field, resultType value.Type) (value.Type, bool) {
	volume := resultType.Volume
	switch field.Name.Text {
	case "cells", "cue":
		return value.CellSetType(volume), true
	case "candidates", "ties":
		return value.ListType(value.AssemblyType(volume)), true
	case "settled":
		return value.BoolType, true
	case "heat":
		return value.HeatType(volume), true
	case "version":
		return value.IntType, true
	}
	checker.report(field.Name.Start, field.Name.End, "a Result has no field called %s: it has cells, candidates, ties, "+
		"settled, heat, cue and version", field.Name.Text)
	return value.NoType, false
}

// heatField checks the fields of heat: where it is, of which kind, and how much.
func (checker *checker) heatField(field *syntax.Field, heatType value.Type) (value.Type, bool) {
	switch field.Name.Text {
	case "cells", "unexplained", "contested":
		return value.CellSetType(heatType.Volume), true
	case "total":
		return value.IntType, true
	case "proportion":
		return value.RatioType, true
	}
	checker.report(field.Name.Start, field.Name.End, "Heat has no field called %s: it has cells, unexplained, contested, "+
		"total and proportion, and .at(cells)", field.Name.Text)
	return value.NoType, false
}

// heatAt checks heat.at(cells): the heat in some cells, as an Int.
func (checker *checker) heatAt(method *syntax.Method, in *scope, heatType value.Type) (value.Type, bool) {
	if len(method.Arguments) != 1 || method.Arguments[0].Label != nil {
		checker.reportAt(method, ".at takes the cells to measure the heat in, as in heat.at(fruit{words{\"red\"}})")
		return value.NoType, false
	}
	if !checker.want(method.Arguments[0].Value, in, value.CellSetType(heatType.Volume), ".at measures the heat in cells") {
		return value.NoType, false
	}
	return value.IntType, true
}
