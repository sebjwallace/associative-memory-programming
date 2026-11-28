package value

import (
	"fmt"
	"math/big"
)

// MaxCells is the most cells a volume or a space can have for now, so that a
// cell set (one bit per cell) stays small enough to hold many of.
const MaxCells = 1 << 24

// Volume is a bounded part of the substrate for schematic memory: cells
// numbered from 1 to its size, and the proportion of them that may be active
// at once, as a range (chapter 5.1). A volume has no shape: its cells have no
// geometry. A volume is not an ordinary value: it is part of the substrate,
// and each one is itself. It takes the name of the let that holds it, which is
// the name its cell sets are shown with.
//
// A volume holds structure: the assemblies written into it, in order. They
// are only ever added to, so the structure at any earlier moment can always
// be read back (Structure).
type Volume struct {
	Name      string
	Size      int
	Lowest    *big.Rat // where density normally rests
	Highest   *big.Rat // how far density may rise
	structure []*Assembly
}

// NewVolume makes a volume, or explains why one can't be made with these
// numbers.
func NewVolume(size Int, lowest, highest Ratio) (*Volume, error) {
	if size.number.Sign() <= 0 {
		return nil, fmt.Errorf("a volume needs at least 1 cell, but its size is %s", size.Show())
	}
	if size.number.Cmp(big.NewInt(MaxCells)) > 0 {
		return nil, fmt.Errorf("a volume can have at most %d cells for now, but its size is %s", MaxCells, size.Show())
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

func (*Volume) Type() Type { return VolumeType }

// HolderName and CellCount make a volume a Holder of cells.
func (volume *Volume) HolderName() string { return volume.Name }
func (volume *Volume) CellCount() int     { return volume.Size }

// Show gives the volume as it would be made: Volume(size: 64, density: 2% to 10%).
func (volume *Volume) Show() string {
	density := Percent(volume.Lowest)
	if volume.Lowest.Cmp(volume.Highest) != 0 {
		density += " to " + Percent(volume.Highest)
	}
	return fmt.Sprintf("Volume(size: %d, density: %s)", volume.Size, density)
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
