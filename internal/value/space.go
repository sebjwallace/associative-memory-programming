package value

import (
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"
)

// Space is spatial memory (chapter 13): points laid out in a shape, each
// holding the same number of cells, its capacity, with a density per point
// (how many of a point's cells may be active at once, as a range of counts).
// The shape is the only geometry in AMP. A point's cells are the values it can
// hold, and a palette, if the space has one, says what each means.
//
// A space's cells are numbered from 1, point by point: every cell of the first
// point, then the next. Points run along the first dimension fastest.
//
// Like a volume, a space is part of the substrate and is itself, and takes the
// name of the let that holds it.
type Space struct {
	Name     string
	Shape    []int // points along each dimension
	Capacity int   // cells at each point
	Palette  *Palette
	Lowest   int // how many of a point's cells are active at rest
	Highest  int // how many may be active at once
}

// NewSpace makes a space, or explains why one can't be made with these
// numbers. The palette may be nil; when there is one, it gives the capacity.
func NewSpace(shape []Int, capacity Int, palette *Palette, lowest, highest Int) (*Space, error) {
	if len(shape) == 0 {
		return nil, fmt.Errorf("a shape needs at least one dimension, as in [16, 8]")
	}
	if palette != nil {
		capacity = NewIntFromGo(len(palette.entries))
	}
	if capacity.number.Sign() <= 0 {
		return nil, fmt.Errorf("a space's capacity is how many cells each point holds, so it must be at least 1, but it is %s",
			capacity.Show())
	}
	cells := new(big.Int).Set(capacity.number)
	places := make([]int, len(shape))
	for dimension, along := range shape {
		if along.number.Sign() <= 0 {
			return nil, fmt.Errorf("a shape needs at least 1 point along each dimension, but it has %s %s",
				along.Show(), DimensionName(dimension, len(shape)))
		}
		cells.Mul(cells, along.number)
		if cells.Cmp(big.NewInt(MaxCells)) > 0 {
			return nil, fmt.Errorf("a space can have at most %d cells for now (points times capacity), but this one has more", MaxCells)
		}
		places[dimension] = int(along.number.Int64())
	}
	space := &Space{Shape: places, Capacity: int(capacity.number.Int64()), Palette: palette}
	switch {
	case lowest.number.Sign() < 0:
		return nil, fmt.Errorf("a space's density counts the cells active at each point, so it can't be less than 0, "+
			"but it starts at %s", lowest.Show())
	case lowest.number.Cmp(highest.number) > 0:
		return nil, fmt.Errorf("a density range runs from low to high, but %s is more than %s", lowest.Show(), highest.Show())
	case highest.number.Sign() == 0:
		return nil, fmt.Errorf("with a density of 0, no cell could ever be active: a point needs room for at least 1, as in density: 0 to 1")
	case highest.number.Cmp(big.NewInt(int64(space.Capacity))) > 0:
		return nil, fmt.Errorf("each point holds %d cells, so no more than %d can be active at once, but the density rises to %s",
			space.Capacity, space.Capacity, highest.Show())
	}
	space.Lowest, space.Highest = int(lowest.number.Int64()), int(highest.number.Int64())
	return space, nil
}

// DimensionName names a dimension, counted from 0, as it is drawn: across,
// down and deep for the first three.
func DimensionName(dimension, dimensions int) string {
	if dimensions <= 3 {
		return [...]string{"across", "down", "deep"}[dimension]
	}
	return fmt.Sprintf("along dimension %d", dimension+1)
}

// CoordinateError explains a coordinate outside a shape.
func CoordinateError(coordinate, space string, dimension int, shape []int) error {
	return fmt.Errorf("coordinate %s is outside %s, which runs 1..%d %s", coordinate, space, shape[dimension],
		DimensionName(dimension, len(shape)))
}

// Points is how many points the space has.
func (space *Space) Points() int {
	points := 1
	for _, along := range space.Shape {
		points *= along
	}
	return points
}

// Cell gives the index of a point's cell: point and value both count from 1.
func (space *Space) Cell(point, value int) int { return (point-1)*space.Capacity + value }

// Coordinates gives a point's coordinates, counted from 1.
func (space *Space) Coordinates(point int) []int {
	coordinates := make([]int, len(space.Shape))
	rest := point - 1
	for dimension, along := range space.Shape {
		coordinates[dimension] = rest%along + 1
		rest /= along
	}
	return coordinates
}

// At gives the cells at one point: all of its capacity.
func (space *Space) At(coordinates []Int) (CellSet, error) {
	if len(coordinates) != len(space.Shape) {
		return CellSet{}, fmt.Errorf("%s has %d dimensions, so .at takes %d coordinates, but was given %d",
			space.Name, len(space.Shape), len(space.Shape), len(coordinates))
	}
	point, stride := 0, 1
	for dimension, coordinate := range coordinates {
		along := space.Shape[dimension]
		if !coordinate.number.IsInt64() || coordinate.number.Int64() < 1 || coordinate.number.Int64() > int64(along) {
			return CellSet{}, CoordinateError(coordinate.Show(), space.Name, dimension, space.Shape)
		}
		point += (int(coordinate.number.Int64()) - 1) * stride
		stride *= along
	}
	cells := emptyCellSet(space)
	for value := 1; value <= space.Capacity; value++ {
		cells.add(space.Cell(point+1, value))
	}
	return cells, nil
}

// Of gives one cell of every point: the cell for a value, by its position in
// the capacity counted from 1.
func (space *Space) Of(value int) (CellSet, error) {
	if value < 1 || value > space.Capacity {
		return CellSet{}, ValueError(fmt.Sprint(value), space.Name, space.Capacity)
	}
	cells := emptyCellSet(space)
	for point := 1; point <= space.Points(); point++ {
		cells.add(space.Cell(point, value))
	}
	return cells, nil
}

// OfEntry gives one cell of every point: the cell for a palette entry.
func (space *Space) OfEntry(entry string) (CellSet, error) {
	if space.Palette == nil {
		return CellSet{}, fmt.Errorf("%s has no palette, so its values have no names: pick one by its position, as in %s.of(1)",
			space.Name, space.Name)
	}
	position, found := space.Palette.Position(entry)
	if !found {
		return CellSet{}, PaletteError(entry, space.Palette)
	}
	return space.Of(position)
}

// Lay lays a list of encodings into the space, one step to a point: the first
// at the given coordinates, the next at the point after it along the first
// dimension, and so on. Each encoding's indexes are the positions of the cells
// it uses at its point, so an encoder whose labels match the space's palette
// writes its text onto the page.
func (space *Space) Lay(encodings List, coordinates []Int) (CellSet, error) {
	start, problem := space.At(coordinates)
	if problem != nil {
		return CellSet{}, problem
	}
	first := (start.Indexes()[0]-1)/space.Capacity + 1 // the point the cells of start belong to
	column := space.Coordinates(first)[0]
	if steps := len(encodings.Items); column+steps-1 > space.Shape[0] {
		return CellSet{}, fmt.Errorf("%d steps laid from %s along the first dimension (across) would run to %d, past %s's edge at %d",
			steps, showCoordinates(coordinates), column+steps-1, space.Name, space.Shape[0])
	}
	cells := emptyCellSet(space)
	for step, item := range encodings.Items {
		encoding := item.(Encoding)
		for _, index := range encoding.Indexes {
			if index > space.Capacity {
				return CellSet{}, fmt.Errorf("the encoding of %q uses index %d, but each point of %s holds %d cells",
					encoding.Label, index, space.Name, space.Capacity)
			}
			cells.add(space.Cell(first+step, index))
		}
	}
	return cells, nil
}

func showCoordinates(coordinates []Int) string {
	parts := make([]string, len(coordinates))
	for index, coordinate := range coordinates {
		parts[index] = coordinate.Show()
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// ValueError explains a position outside a space's capacity.
func ValueError(position, space string, capacity int) error {
	return fmt.Errorf("each point of %s holds %d cells, so a value's position is 1..%d, but this is %s",
		space, capacity, capacity, position)
}

// PaletteError explains an entry that isn't in a palette.
func PaletteError(entry string, palette *Palette) error {
	return fmt.Errorf("%q is not in the palette, which holds %s", entry, palette.Show())
}

func (*Space) Type() Type { return SpaceType }

// HolderName and CellCount make a space a Holder of cells.
func (space *Space) HolderName() string { return space.Name }
func (space *Space) CellCount() int     { return space.Points() * space.Capacity }

// Show gives the space as it would be made: Space(shape: [16, 8], capacity: 1,
// density: 0 to 1), or with its palette in place of the capacity.
func (space *Space) Show() string {
	holds := fmt.Sprintf("capacity: %d", space.Capacity)
	if space.Palette != nil {
		holds = "palette: " + space.Palette.Show()
	}
	return fmt.Sprintf("Space(shape: %s, %s, density: %s)", ShowShape(space.Shape), holds, space.DensityText())
}

// DensityText gives the density as it is written: 0 to 1, or 1.
func (space *Space) DensityText() string {
	if space.Lowest == space.Highest {
		return fmt.Sprint(space.Lowest)
	}
	return fmt.Sprintf("%d to %d", space.Lowest, space.Highest)
}

// ShowShape gives a shape as it is written: [16, 8].
func ShowShape(shape []int) string {
	var parts []string
	for _, along := range shape {
		parts = append(parts, fmt.Sprint(along))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Palette says what each of a point's cells means (chapter 13.5): its first
// entry means a point's first cell, and so on. A palette is an ordinary
// value: immutable, and it may be a const.
type Palette struct {
	entries []string
}

// NewPalette makes a palette with one entry for each character of the text.
func NewPalette(text string) (*Palette, error) {
	if text == "" {
		return nil, fmt.Errorf("a palette needs at least one entry: one for each character, as in Palette(\"abc\")")
	}
	palette := &Palette{}
	seen := map[string]bool{}
	for _, character := range text {
		entry := string(character)
		if seen[entry] {
			return nil, fmt.Errorf("%q is in the palette twice, but each entry must mean one cell", entry)
		}
		seen[entry] = true
		palette.entries = append(palette.entries, entry)
	}
	return palette, nil
}

// IsOneEntry reports whether text is a single character, as a palette entry is.
func IsOneEntry(text string) bool { return utf8.RuneCountInString(text) == 1 }

func (*Palette) Type() Type { return PaletteType }

// Size is how many entries the palette holds.
func (palette *Palette) Size() int { return len(palette.entries) }

// Entry gives the entry for a position, counted from 1.
func (palette *Palette) Entry(position int) string { return palette.entries[position-1] }

// Position gives the position of an entry, counted from 1.
func (palette *Palette) Position(entry string) (int, bool) {
	for index, candidate := range palette.entries {
		if candidate == entry {
			return index + 1, true
		}
	}
	return 0, false
}

// Show gives the palette as it is written: Palette("abc").
func (palette *Palette) Show() string {
	return `Palette("` + strings.Join(palette.entries, "") + `")`
}
