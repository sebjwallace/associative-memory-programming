package value

import (
	"fmt"
	"math/bits"
	"strings"
)

// Holder is what holds cells: a volume or a space. Each is part of the
// substrate and is itself, so two holders are the same only when they are the
// same one.
type Holder interface {
	Value
	HolderName() string // the name of the let that holds it
	CellCount() int
}

// CellSet is a set of cells in one volume or space, and nothing more
// (chapter 5.3). It is held as bits, one per cell.
type CellSet struct {
	holder Holder
	bits   []uint64
}

// NewCellSet makes the cell set of the given indexes, counted from 1.
func NewCellSet(holder Holder, indexes []Int) (CellSet, error) {
	cells := emptyCellSet(holder)
	for _, index := range indexes {
		if !index.number.IsInt64() || index.number.Int64() < 1 || index.number.Int64() > int64(holder.CellCount()) {
			return CellSet{}, IndexError(index.Show(), holder.HolderName(), holder.CellCount())
		}
		cells.add(int(index.number.Int64()))
	}
	return cells, nil
}

// FromEncodings turns encodings into a holder's cells: every index of every
// encoding, all at once (chapter 6.3).
func FromEncodings(holder Holder, encodings []Encoding) (CellSet, error) {
	cells := emptyCellSet(holder)
	for _, encoding := range encodings {
		for _, index := range encoding.Indexes {
			if index > holder.CellCount() {
				return CellSet{}, fmt.Errorf("the encoding of %q uses index %d, but %s has %d cells",
					encoding.Label, index, holder.HolderName(), holder.CellCount())
			}
			cells.add(index)
		}
	}
	return cells, nil
}

// IndexError explains an index outside a volume or space, as in chapter 5.2.
func IndexError(index, holder string, size int) error {
	return fmt.Errorf("index %s is outside %s (1..%d)", index, holder, size)
}

func emptyCellSet(holder Holder) CellSet {
	return CellSet{holder: holder, bits: make([]uint64, (holder.CellCount()+63)/64)}
}

func (cells *CellSet) add(index int) {
	cell := index - 1
	cells.bits[cell/64] |= 1 << (cell % 64)
}

func (cells CellSet) Type() Type { return CellSetType(cells.holder.HolderName()) }

// Holder gives the volume or space the cell set belongs to.
func (cells CellSet) Holder() Holder { return cells.holder }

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
	return cells.holder.HolderName() + "{" + strings.Join(parts, ", ") + "}"
}

// combine makes a new cell set, cell by cell, from two of the same holder.
func combine(left, right CellSet, each func(left, right uint64) uint64) CellSet {
	if left.holder != right.holder {
		panic(fmt.Sprintf("value: cell sets of %s and %s were mixed; the checker should have stopped this",
			left.holder.HolderName(), right.holder.HolderName()))
	}
	result := emptyCellSet(left.holder)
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
