package value

import (
	"fmt"
)

// Assembly is a piece of structure in a volume (chapter 7.2): a group of cells
// whose connections loop back on each other, so that enough of it being active
// brings back the rest. An Assembly value is a reference to structure, not a
// container: it can be examined and composed, never edited.
type Assembly struct {
	volume *Volume
	Name   string // the let that holds it, if one does: the name results show it by
	Number int    // its place in the volume's structure, counted from 1, in the order written
	Cells  CellSet
	Fixed  bool // can never be outcompeted (chapter 7.4)
	Source Source
}

// Write adds an assembly to the volume's structure. Structure is only ever
// added (the system contract: nothing breaks), so writing never changes an
// assembly already there; it adds a new one, which competes with the old.
func (volume *Volume) Write(cells CellSet, fixed bool, source Source) (*Assembly, error) {
	if cells.holder != Holder(volume) {
		panic("value: an assembly was written with cells of another volume; the checker should have stopped this")
	}
	count := cells.Count()
	switch {
	case count == 0:
		return nil, fmt.Errorf("an assembly binds cells, but this one would bind none")
	case count > volume.MostActive():
		return nil, fmt.Errorf("this assembly would bind %d cells, but at most %d of %s's cells can be active at once "+
			"(its highest density), so it could never be wholly active", count, volume.MostActive(), volume.Name)
	}
	assembly := &Assembly{volume: volume, Number: len(volume.structure) + 1, Cells: cells, Fixed: fixed, Source: source}
	volume.structure = append(volume.structure, assembly)
	return assembly, nil
}

// Version is how many assemblies the volume's structure holds: it counts up by
// one with every write, so a version names the structure as it was then.
func (volume *Volume) Version() int { return len(volume.structure) }

// Structure gives the assemblies the volume held at a version: the first ones
// written, since structure is only ever added.
func (volume *Volume) Structure(version int) []*Assembly {
	return append([]*Assembly(nil), volume.structure[:min(version, len(volume.structure))]...)
}

func (assembly *Assembly) Type() Type { return AssemblyType(assembly.volume.Name) }

// Label gives the assembly's name for showing it in a result: the let that
// holds it, or its number when nothing does.
func (assembly *Assembly) Label() string {
	if assembly.Name != "" {
		return assembly.Name
	}
	return fmt.Sprintf("assembly %d", assembly.Number)
}

// Volume gives the volume the assembly is in.
func (assembly *Assembly) Volume() *Volume { return assembly.volume }

// Show gives the assembly: its number, its cells, whether it is fixed, and
// where it came from.
func (assembly *Assembly) Show() string {
	fixed := ""
	if assembly.Fixed {
		fixed = ", fixed"
	}
	return fmt.Sprintf("assembly %d of %s: %s%s, %s", assembly.Number, assembly.volume.Name, assembly.Cells.Show(), fixed,
		assembly.Source.Show())
}

// AssemblyType is the type of an assembly in the named volume: Assembly[fruit].
func AssemblyType(volume string) Type { return Type{Kind: AssemblyKind, Volume: volume} }
