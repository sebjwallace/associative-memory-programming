package value

import (
	"fmt"
	"math/big"
	"math/bits"
	"strings"
)

// MaxVolumeSize is the most cells a volume can have for now, so that a cell
// set (one bit per cell) stays small enough to hold many of.
const MaxVolumeSize = 1 << 24

// Volume is a bounded part of the substrate: cells numbered from 1 to its
// size, and the proportion of them that may be active at once, as a range
// (chapter 5.1). A volume is not an ordinary value: it is part of the
// substrate, and each one is itself. It takes the name of the let that holds
// it, which is the name its cell sets are shown with.
//
// A volume may have a shape instead of just a size (chapter 13.3): a number
// of places along each dimension, one cell to a place. Its cells can then be
// found by coordinates as well as by index, counted from 1. Indexes run along
// the first dimension first: in a shape of [12, 8], index 13 is at (1, 2).
// A shape is geometry and nothing more: which places are where.
type Volume struct {
	Name    string
	Size    int
	Shape   []int    // places along each dimension; nil for a volume with only a size
	Lowest  *big.Rat // where density normally rests
	Highest *big.Rat // how far density may rise
}

// NewVolume makes a volume, or explains why one can't be made with these
// numbers.
func NewVolume(size Int, lowest, highest Ratio) (*Volume, error) {
	if size.number.Sign() <= 0 {
		return nil, fmt.Errorf("a volume needs at least 1 cell, but its size is %s", size.Show())
	}
	if size.number.Cmp(big.NewInt(MaxVolumeSize)) > 0 {
		return nil, fmt.Errorf("a volume can have at most %d cells for now, but its size is %s", MaxVolumeSize, size.Show())
	}
	volume := &Volume{Size: int(size.number.Int64()), Lowest: lowest.fraction, Highest: highest.fraction}
	if problem := volume.checkDensity(); problem != nil {
		return nil, problem
	}
	return volume, nil
}

func (volume *Volume) checkDensity() error {
	zero, whole := new(big.Rat), big.NewRat(1, 1)
	switch {
	case volume.Lowest.Cmp(zero) <= 0:
		return fmt.Errorf("a volume's density is the share of its cells that may be active, so it must be more than 0%%, "+
			"but it starts at %s", Percent(volume.Lowest))
	case volume.Highest.Cmp(whole) > 0:
		return fmt.Errorf("a volume's density can be at most 100%% (every cell active), but it rises to %s", Percent(volume.Highest))
	case volume.Lowest.Cmp(volume.Highest) > 0:
		return fmt.Errorf("a density range runs from low to high, but %s is more than %s", Percent(volume.Lowest), Percent(volume.Highest))
	}
	mostActive := new(big.Rat).Mul(volume.Highest, new(big.Rat).SetInt64(int64(volume.Size)))
	if mostActive.Cmp(whole) < 0 {
		return fmt.Errorf("at %s of %d cells, not even one cell could ever be active: "+
			"raise the density or the size", Percent(volume.Highest), volume.Size)
	}
	return nil
}

// NewShapedVolume makes a volume with a shape: so many places along each
// dimension, one cell to a place.
func NewShapedVolume(shape []Int, lowest, highest Ratio) (*Volume, error) {
	if len(shape) == 0 {
		return nil, fmt.Errorf("a shape needs at least one dimension, as in [12, 8]")
	}
	size := big.NewInt(1)
	places := make([]int, len(shape))
	for dimension, along := range shape {
		if along.number.Sign() <= 0 {
			return nil, fmt.Errorf("a shape needs at least 1 place along each dimension, but it has %s %s",
				along.Show(), DimensionName(dimension, len(shape)))
		}
		size.Mul(size, along.number)
		if size.Cmp(big.NewInt(MaxVolumeSize)) > 0 {
			return nil, fmt.Errorf("a volume can have at most %d cells for now, but this shape has more", MaxVolumeSize)
		}
		places[dimension] = int(along.number.Int64())
	}
	volume, problem := NewVolume(Int{size}, lowest, highest)
	if problem != nil {
		return nil, problem
	}
	volume.Shape = places
	return volume, nil
}

// DimensionName names a dimension, counted from 0, as it is drawn: across,
// down and deep for the first three.
func DimensionName(dimension, dimensions int) string {
	if dimensions <= 3 {
		return [...]string{"across", "down", "deep"}[dimension]
	}
	return fmt.Sprintf("along dimension %d", dimension+1)
}

// At gives the one cell at the given coordinates, counted from 1.
func (volume *Volume) At(coordinates []Int) (CellSet, error) {
	if volume.Shape == nil {
		return CellSet{}, fmt.Errorf("%s has no shape, so its cells have no coordinates: "+
			"make it with Volume(shape: [...], ...) to use .at, or pick cells by index, as in %s{3}", volume.Name, volume.Name)
	}
	if len(coordinates) != len(volume.Shape) {
		return CellSet{}, fmt.Errorf("%s has %d dimensions, so .at takes %d coordinates, but was given %d",
			volume.Name, len(volume.Shape), len(volume.Shape), len(coordinates))
	}
	index, stride := 0, 1
	for dimension, coordinate := range coordinates {
		along := volume.Shape[dimension]
		if !coordinate.number.IsInt64() || coordinate.number.Int64() < 1 || coordinate.number.Int64() > int64(along) {
			return CellSet{}, CoordinateError(coordinate.Show(), volume.Name, dimension, volume.Shape)
		}
		index += (int(coordinate.number.Int64()) - 1) * stride
		stride *= along
	}
	return NewCellSet(volume, []Int{NewIntFromGo(index + 1)})
}

// CoordinateError explains a coordinate outside a shape.
func CoordinateError(coordinate, volume string, dimension int, shape []int) error {
	return fmt.Errorf("coordinate %s is outside %s, which runs 1..%d %s", coordinate, volume, shape[dimension],
		DimensionName(dimension, len(shape)))
}

func (*Volume) Type() Type { return VolumeType }

// Show gives the volume as it would be made: Volume(size: 64, density: 2% to
// 10%), or Volume(shape: [12, 8], ...).
func (volume *Volume) Show() string {
	density := Percent(volume.Lowest)
	if volume.Lowest.Cmp(volume.Highest) != 0 {
		density += " to " + Percent(volume.Highest)
	}
	if volume.Shape != nil {
		return fmt.Sprintf("Volume(shape: %s, density: %s)", ShowShape(volume.Shape), density)
	}
	return fmt.Sprintf("Volume(size: %d, density: %s)", volume.Size, density)
}

// ShowShape gives a shape as it is written: [12, 8].
func ShowShape(shape []int) string {
	var parts []string
	for _, along := range shape {
		parts = append(parts, fmt.Sprint(along))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// MostActive is how many cells may be active at once at the highest density,
// rounded down.
func (volume *Volume) MostActive() int {
	most := new(big.Rat).Mul(volume.Highest, new(big.Rat).SetInt64(int64(volume.Size)))
	return int(new(big.Int).Quo(most.Num(), most.Denom()).Int64())
}

// Percent gives a ratio compactly: 2% when it is a whole percentage, and the
// exact fraction otherwise, such as 1/200.
func Percent(fraction *big.Rat) string {
	percent := new(big.Rat).Mul(fraction, big.NewRat(100, 1))
	if percent.IsInt() {
		return percent.Num().String() + "%"
	}
	return fraction.RatString()
}

// CellSet is a set of cells in one volume, and nothing more (chapter 5.3). It
// is held as bits, one per cell.
type CellSet struct {
	volume *Volume
	bits   []uint64
}

// NewCellSet makes the cell set of the given indexes, counted from 1.
func NewCellSet(volume *Volume, indexes []Int) (CellSet, error) {
	cells := emptyCellSet(volume)
	for _, index := range indexes {
		if !index.number.IsInt64() || index.number.Int64() < 1 || index.number.Int64() > int64(volume.Size) {
			return CellSet{}, IndexError(index.Show(), volume)
		}
		cell := int(index.number.Int64()) - 1
		cells.bits[cell/64] |= 1 << (cell % 64)
	}
	return cells, nil
}

// IndexError explains an index outside a volume, as in chapter 5.2.
func IndexError(index string, volume *Volume) error {
	return fmt.Errorf("index %s is outside %s (1..%d)", index, volume.Name, volume.Size)
}

func emptyCellSet(volume *Volume) CellSet {
	return CellSet{volume: volume, bits: make([]uint64, (volume.Size+63)/64)}
}

func (cells CellSet) Type() Type { return CellSetType(cells.volume.Name) }

// Volume gives the volume the cell set belongs to.
func (cells CellSet) Volume() *Volume { return cells.volume }

// Indexes gives the cells in the set, by index, in order.
func (cells CellSet) Indexes() []int {
	var indexes []int
	for word, bitsInWord := range cells.bits {
		for bitsInWord != 0 {
			bit := bits.TrailingZeros64(bitsInWord)
			indexes = append(indexes, word*64+bit+1)
			bitsInWord &= bitsInWord - 1
		}
	}
	return indexes
}

// Has reports whether the cell at an index, counted from 1, is in the set.
func (cells CellSet) Has(index int) bool {
	cell := index - 1
	return cells.bits[cell/64]&(1<<(cell%64)) != 0
}

// Count is how many cells are in the set.
func (cells CellSet) Count() int {
	count := 0
	for _, word := range cells.bits {
		count += bits.OnesCount64(word)
	}
	return count
}

// Show gives the cell set as it is written: fruit{3, 7}.
func (cells CellSet) Show() string {
	var parts []string
	for _, index := range cells.Indexes() {
		parts = append(parts, fmt.Sprint(index))
	}
	return cells.volume.Name + "{" + strings.Join(parts, ", ") + "}"
}

// combine makes a new cell set, cell by cell, from two of the same volume.
func combine(left, right CellSet, each func(left, right uint64) uint64) CellSet {
	if left.volume != right.volume {
		panic(fmt.Sprintf("value: cell sets of %s and %s were mixed; the checker should have stopped this",
			left.volume.Name, right.volume.Name))
	}
	result := emptyCellSet(left.volume)
	for word := range result.bits {
		result.bits[word] = each(left.bits[word], right.bits[word])
	}
	return result
}

func sameCells(left, right CellSet) bool {
	return combine(left, right, func(left, right uint64) uint64 { return left ^ right }).Count() == 0
}

// within reports whether every cell of inner is in outer.
func within(inner, outer CellSet) bool {
	return combine(inner, outer, func(inner, outer uint64) uint64 { return inner &^ outer }).Count() == 0
}
