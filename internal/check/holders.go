package check

import (
	"github.com/sebjwallace/associative-memory-programming/internal/eval"
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// Making volumes, spaces and palettes, and finding cells in a space.

const (
	volumeExample = "Volume(size: 64, density: 2% to 10%)"
	spaceExample  = "Space(shape: [16, 8], capacity: 1, density: 0 to 1), or with palette: in place of capacity:"
)

// labelled checks that a call's values carry the labels expected, in order.
// One of the choices may be given for each, as in a capacity or a palette.
func (checker *checker) labelled(call *syntax.Call, example string, expected ...[]string) bool {
	if len(call.Arguments) != len(expected) {
		checker.reportAt(call, "%s takes %d values, labelled, as in %s; this call gives %d", call.Callee.Text,
			len(expected), example, len(call.Arguments))
		return false
	}
	for index, argument := range call.Arguments {
		matches := false
		for _, choice := range expected[index] {
			matches = matches || (argument.Label != nil && argument.Label.Text == choice)
		}
		if !matches {
			checker.reportAt(call, "%s's values are labelled, as in %s", call.Callee.Text, example)
			return false
		}
	}
	return true
}

// want checks that an expression has the type expected, explaining what it is
// for when it doesn't.
func (checker *checker) want(expr syntax.Expr, in *scope, expected value.Type, what string) bool {
	found, ok := checker.expr(expr, in)
	if ok && found != expected {
		checker.reportAt(expr, "%s, %s, but this is %s", what, expected.Describe(), found.Describe())
		return false
	}
	return ok
}

// volume checks Volume(size: 64, density: 2% to 10%). The density may also be
// a single ratio, where it rests and rises no further.
func (checker *checker) volume(call *syntax.Call, in *scope) (value.Type, bool) {
	if len(call.Arguments) > 0 && call.Arguments[0].Label != nil && call.Arguments[0].Label.Text == "shape" {
		checker.reportAt(call, "a volume has no shape: its cells have no geometry. For spatial memory, make a Space, as in %s", spaceExample)
		return value.NoType, false
	}
	if !checker.labelled(call, volumeExample, []string{"size"}, []string{"density"}) {
		return value.NoType, false
	}
	ok := checker.want(call.Arguments[0].Value, in, value.IntType, "a volume's size is how many cells it has")
	for _, end := range densityEnds(call.Arguments[1].Value) {
		ok = checker.want(end, in, value.RatioType, "a volume's density is the share of its cells that may be active") && ok
	}
	return value.VolumeType, ok && checker.checkMade(call, in)
}

// space checks Space(shape: [16, 8], capacity: 1, density: 0 to 1), or the
// same with a palette in place of the capacity.
func (checker *checker) space(call *syntax.Call, in *scope) (value.Type, bool) {
	if !checker.labelled(call, spaceExample, []string{"shape"}, []string{"capacity", "palette"}, []string{"density"}) {
		return value.NoType, false
	}
	ok := checker.shape(call.Arguments[0].Value, in)
	if call.Arguments[1].Label.Text == "capacity" {
		ok = checker.want(call.Arguments[1].Value, in, value.IntType, "a space's capacity is how many cells each point holds") && ok
	} else {
		ok = checker.want(call.Arguments[1].Value, in, value.PaletteType, "a space's palette says what each of a point's cells means") && ok
	}
	for _, end := range densityEnds(call.Arguments[2].Value) {
		ok = checker.want(end, in, value.IntType, "a space's density counts the cells that may be active at each point") && ok
	}
	return value.SpaceType, ok && checker.checkMade(call, in)
}

// shape checks a space's shape: so many points along each dimension, as in
// [16, 8].
func (checker *checker) shape(shape syntax.Expr, in *scope) bool {
	list, isList := shape.(*syntax.List)
	if !isList || len(list.Elements) == 0 {
		checker.reportAt(shape, "a space's shape is the number of points along each dimension, in brackets, as in shape: [16, 8]")
		return false
	}
	ok := true
	for _, along := range list.Elements {
		ok = checker.want(along, in, value.IntType, "a shape counts points along each dimension") && ok
	}
	return ok
}

// palette checks Palette("abc"): one entry for each character of the text.
func (checker *checker) palette(call *syntax.Call, in *scope) (value.Type, bool) {
	if len(call.Arguments) != 1 || call.Arguments[0].Label != nil {
		checker.reportAt(call, "Palette takes one text, unlabelled, with a character for each entry, as in Palette(\"abc\")")
		return value.NoType, false
	}
	if !checker.want(call.Arguments[0].Value, in, value.TextType, "a palette is made from text, one entry for each character") {
		return value.NoType, false
	}
	if known, isKnown := checker.constant(call.Arguments[0].Value, in); isKnown {
		if _, problem := value.NewPalette(known.(value.Text).String()); problem != nil {
			checker.reportAt(call, "%s", problem.Error())
			return value.NoType, false
		}
	}
	return value.PaletteType, true
}

// checkMade reports, before running, why a volume or space made from
// constants can't be made.
func (checker *checker) checkMade(call *syntax.Call, in *scope) bool {
	if _, known := checker.knownHolder(call, in); !known && checker.madeProblem != nil {
		checker.reportAt(call, "%s", checker.madeProblem.Error())
		checker.madeProblem = nil
		return false
	}
	return true
}

// densityEnds gives the ends of a density: both ends of a range, or the one
// value when it is a single value.
func densityEnds(density syntax.Expr) []syntax.Expr {
	if spread, isRange := density.(*syntax.Range); isRange {
		return []syntax.Expr{spread.Low, spread.High}
	}
	return []syntax.Expr{density}
}

// knownHolder makes the volume or space a call describes, when everything it
// is made from is constant, so it can be checked before running. When it is
// constant but can't be made, the reason is left in madeProblem.
func (checker *checker) knownHolder(call *syntax.Call, in *scope) (value.Holder, bool) {
	checker.madeProblem = nil
	switch call.Callee.Text {
	case "Volume", "Space":
	default:
		return nil, false
	}
	for _, argument := range call.Arguments {
		if !isConstant(argument.Value, in) {
			return nil, false
		}
	}
	made, problem := eval.Expr(call, eval.Scope{Values: checker.constants})
	if problem != nil {
		checker.madeProblem = problem
		return nil, false
	}
	return made.(value.Holder), true
}

// method checks a method call on a value: so far, space.at(x, y), the cells
// at a point, and space.of(value), one cell of every point.
func (checker *checker) method(method *syntax.Method, in *scope) (value.Type, bool) {
	targetType, ok := checker.expr(method.Target, in)
	if !ok {
		return value.NoType, false
	}
	name := method.Name
	switch {
	case targetType.Kind == value.SpaceKind && (name.Text == "at" || name.Text == "of" || name.Text == "lay"):
	case targetType.Kind == value.EncoderKind && name.Text == "encode":
		return checker.encode(method, in)
	case targetType.Kind == value.HeatKind && name.Text == "at":
		return checker.heatAt(method, in, targetType)
	case targetType.Kind == value.VolumeKind && (name.Text == "at" || name.Text == "of"):
		checker.report(name.Start, name.End, ".%s finds cells by where they are in a space, and a volume has no shape: "+
			"pick a volume's cells by index, as in fruit{3}", name.Text)
		return value.NoType, false
	case targetType.Kind == value.SpaceKind:
		checker.report(name.Start, name.End, "a Space has no method called %s: so far it has .at(...), .of(...) and .lay(...)", name.Text)
		return value.NoType, false
	case targetType.Kind == value.EncoderKind:
		checker.report(name.Start, name.End, "an Encoder has no method called %s: so far it has .encode(...)", name.Text)
		return value.NoType, false
	default:
		checker.report(name.Start, name.End, "%s has no methods", targetType.Describe())
		return value.NoType, false
	}

	reference, isName := unwrap(method.Target).(*syntax.NameRef)
	if !isName {
		checker.reportAt(method.Target, "use .%s on a space by its name, so the cell set it gives has a space to name", name.Text)
		return value.NoType, false
	}
	spaceName := reference.Name.Text
	known := in.visible[spaceName].space
	for _, argument := range method.Arguments {
		if argument.Label != nil {
			checker.report(argument.Label.Start, argument.Label.End, ".%s's values have no labels", name.Text)
			ok = false
		}
	}
	if !ok {
		return value.NoType, false
	}
	switch name.Text {
	case "at":
		ok = checker.coordinates(method, in, spaceName, known)
	case "lay":
		ok = checker.lay(method, in, spaceName, known)
	default:
		ok = checker.valueOf(method, in, spaceName, known)
	}
	if !ok {
		return value.NoType, false
	}
	return value.CellSetType(spaceName), true
}

// coordinates checks the coordinates of space.at(x, y): one Int for each
// dimension, inside the shape when it is known.
func (checker *checker) coordinates(method *syntax.Method, in *scope, spaceName string, known *value.Space) bool {
	if known != nil && len(method.Arguments) != len(known.Shape) {
		checker.reportAt(method, "%s has %d dimensions, so .at takes %d coordinates, but this gives %d", spaceName,
			len(known.Shape), len(known.Shape), len(method.Arguments))
		return false
	}
	ok := true
	for dimension, argument := range method.Arguments {
		coordinateOK := checker.want(argument.Value, in, value.IntType, "a coordinate is a point along a dimension")
		if coordinateOK && known != nil {
			if coordinate, constant := checker.constant(argument.Value, in); constant {
				place := coordinate.(value.Int)
				if place.Compare(1) < 0 || place.Compare(known.Shape[dimension]) > 0 {
					checker.reportAt(argument.Value, "%s", value.CoordinateError(place.Show(), spaceName, dimension, known.Shape).Error())
					coordinateOK = false
				}
			}
		}
		ok = ok && coordinateOK
	}
	return ok
}

// valueOf checks space.of(value): one value, an entry of the palette or a
// position within the capacity.
func (checker *checker) valueOf(method *syntax.Method, in *scope, spaceName string, known *value.Space) bool {
	if len(method.Arguments) != 1 {
		checker.reportAt(method, ".of takes one value: an entry of %s's palette, as in %s.of(\"a\"), or a position within "+
			"its capacity, as in %s.of(1)", spaceName, spaceName, spaceName)
		return false
	}
	argument := method.Arguments[0].Value
	valueType, ok := checker.expr(argument, in)
	if !ok {
		return false
	}
	if valueType != value.TextType && valueType != value.IntType {
		checker.reportAt(argument, ".of takes an entry of the palette, a Text, or a position within the capacity, an Int, "+
			"but this is %s", valueType.Describe())
		return false
	}
	fixed, constant := checker.constant(argument, in)
	if !constant || known == nil {
		return true
	}
	var problem error
	switch fixed := fixed.(type) {
	case value.Int:
		if fixed.Compare(1) < 0 || fixed.Compare(known.Capacity) > 0 {
			problem = value.ValueError(fixed.Show(), spaceName, known.Capacity)
		}
	case value.Text:
		named := *known
		named.Name = spaceName
		_, problem = named.OfEntry(fixed.String())
	}
	if problem != nil {
		checker.reportAt(argument, "%s", problem.Error())
		return false
	}
	return true
}
