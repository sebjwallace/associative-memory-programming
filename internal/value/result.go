package value

import (
	"fmt"
	"sort"
	"strings"
)

// Asking a volume (chapter 8). This is the smallest engine that keeps heat
// honest, working at the level of assemblies: a cue is a cell set, and each
// assembly's support for it is a count, how many of the cue's cells it
// accounts for (the system contract's CAP-2 and CON-6: no weights, only counts
// that come from the structure itself). Asking only reads: the volume's
// structure is exactly as it was afterwards.

// Candidate is one assembly a question found, and how well it fitted the cue.
type Candidate struct {
	Assembly *Assembly
	Given    int // cells of the cue it accounts for
	Recalled int // cells it brings back that the cue didn't give
	Support  int // cells it accounted for in the contest it was part of: what it competed with
}

func (candidate Candidate) show() string {
	return fmt.Sprintf("%s (%d given, %d recalled)", candidate.Assembly.Label(), candidate.Given, candidate.Recalled)
}

// Result is what asking a volume gives: what was found, the rivals that tied
// and were held open, the heat left over, what was asked, and which version
// of the volume's structure answered (chapter 8.3).
type Result struct {
	Asked     string // complete or touch
	Volume    *Volume
	Cue       CellSet
	Completed []Candidate   // what settled, in the order it did; for touch, everything reached, ranked
	Ties      [][]Candidate // each a group of rivals equally supported, none of them taken
	Heat      Heat
	Version   int
	Steps     []Step // how a completion went, contest by contest, so it can be stepped through
}

// Step is one step of a completion: a contest over the cue cells still open,
// and what it settled; or, last, the cells nothing claimed. It records where
// the completion stood afterwards, so each step can be shown as it was.
type Step struct {
	Volume      *Volume
	Number      int
	Of          int           // how many steps the completion took
	Open        CellSet       // cue cells still open when the step began
	Rivals      []Candidate   // every assembly claiming some of them, strongest first
	Won         []Candidate   // what settled in this step
	Ties        [][]Candidate // rivals held open in this step
	Unexplained CellSet       // cue cells nothing claimed (the last step, if any are left)
	Found       CellSet       // every cell of what has completed so far
	Contested   CellSet       // heat from ties so far
	Left        CellSet       // cue cells still open after this step
}

func (step Step) Type() Type { return Type{Kind: StepKind, Volume: step.Volume.Name} }

// Show says what happened in the step: the outcome first, since a long list
// of rivals may not all fit, then the cells contested and every rival's support.
func (step Step) Show() string {
	if step.Unexplained.Count() > 0 && len(step.Rivals) == 0 {
		return fmt.Sprintf("nothing claims %s, so it is unexplained heat", step.Unexplained.Show())
	}
	var rivals []string
	for _, rival := range step.Rivals {
		fixed := ""
		if rival.Assembly.Fixed {
			fixed = "fixed, "
		}
		rivals = append(rivals, fmt.Sprintf("%s (%s%s)", rival.Assembly.Label(), fixed, counted(rival.Support, "cell", "cells")))
	}
	var outcome []string
	for _, won := range step.Won {
		outcome = append(outcome, won.Assembly.Label()+" settles")
	}
	for _, tie := range step.Ties {
		var tied []string
		for _, rival := range tie {
			tied = append(tied, rival.Assembly.Label())
		}
		outcome = append(outcome, strings.Join(tied, " | ")+" tie, held open")
	}
	return fmt.Sprintf("%s, over %s; rivals: %s", strings.Join(outcome, ", "), step.Open.Show(), strings.Join(rivals, ", "))
}

func (result Result) Type() Type { return ResultType(result.Volume.Name) }

// Cells gives every cell of what completed (or, for touch, was reached).
func (result Result) Cells() CellSet {
	cells := emptyCellSet(result.Volume)
	for _, candidate := range result.Completed {
		cells = combine(cells, candidate.Assembly.Cells, func(left, right uint64) uint64 { return left | right })
	}
	return cells
}

// Tied gives every assembly held open in a tie.
func (result Result) Tied() []*Assembly {
	var tied []*Assembly
	for _, group := range result.Ties {
		for _, candidate := range group {
			tied = append(tied, candidate.Assembly)
		}
	}
	return tied
}

// Settled reports whether the question was answered with nothing held open:
// something was found, and nothing tied.
func (result Result) Settled() bool { return len(result.Completed) > 0 && len(result.Ties) == 0 }

// Show gives the result in a line: what completed, what tied, and the heat.
func (result Result) Show() string {
	var parts []string
	switch {
	case len(result.Completed) == 0:
		parts = append(parts, "nothing "+map[string]string{"complete": "completed", "touch": "touched"}[result.Asked])
	case result.Asked == "touch":
		var touched []string
		for _, candidate := range result.Completed {
			touched = append(touched, fmt.Sprintf("%s (%d of %d)", candidate.Assembly.Label(), candidate.Given,
				candidate.Assembly.Cells.Count()))
		}
		parts = append(parts, "touched "+strings.Join(touched, ", "))
	default:
		var completed []string
		for _, candidate := range result.Completed {
			completed = append(completed, candidate.show())
		}
		verb := "completed to "
		if len(result.Ties) > 0 {
			verb = "settled "
		}
		parts = append(parts, verb+strings.Join(completed, ", "))
	}
	if len(result.Ties) == 0 {
		parts = append(parts, "no ties")
	}
	for _, group := range result.Ties {
		var rivals []string
		for _, candidate := range group {
			rivals = append(rivals, candidate.Assembly.Label())
		}
		parts = append(parts, fmt.Sprintf("tied: %s (%s each)", strings.Join(rivals, " | "), counted(group[0].Support, "cell", "cells")))
	}
	parts = append(parts, "heat: "+result.Heat.describe())
	return strings.Join(parts, "; ")
}

// Heat is what does not fit (chapter 9), at cells: cells of the cue that
// nothing accounts for (unexplained), and cells rivals claimed equally and
// that no one of them could take (contested). Each hot cell holds one unit of
// heat, so heat is a count.
type Heat struct {
	volume      *Volume
	Unexplained CellSet
	Contested   CellSet
}

func (heat Heat) Type() Type { return HeatType(heat.volume.Name) }

// Cells gives every cell with any heat.
func (heat Heat) Cells() CellSet {
	return combine(heat.Unexplained, heat.Contested, func(left, right uint64) uint64 { return left | right })
}

// Total is how much heat there is in all.
func (heat Heat) Total() int { return heat.Cells().Count() }

// At gives the heat in some cells.
func (heat Heat) At(cells CellSet) int {
	return combine(heat.Cells(), cells, func(left, right uint64) uint64 { return left & right }).Count()
}

// Volume gives the volume the heat is in.
func (heat Heat) Volume() *Volume { return heat.volume }

func (heat Heat) describe() string {
	var parts []string
	if heat.Unexplained.Count() > 0 {
		parts = append(parts, "unexplained at "+heat.Unexplained.Show())
	}
	if heat.Contested.Count() > 0 {
		parts = append(parts, "contested at "+heat.Contested.Show())
	}
	if parts == nil {
		return "none"
	}
	return strings.Join(parts, ", ")
}

// Show gives the heat: where it is, and of which kind.
func (heat Heat) Show() string { return heat.describe() }

// ResultType is the type of a result from the named volume: Result[fruit].
func ResultType(volume string) Type { return Type{Kind: ResultKind, Volume: volume} }

// HeatType is the type of heat in the named volume: Heat[fruit].
func HeatType(volume string) Type { return Type{Kind: HeatKind, Volume: volume} }

// rival is a candidate in a contest: an assembly, or several written with
// the same cells, which say the same thing.
type rival struct {
	assembly *Assembly // the first written
	support  int
}

// Complete completes a cue to the whole it is part of (chapter 8.2). Rivals
// for the cue's cells compete, and the better supported wins: a fixed assembly
// always wins over one that isn't (chapter 7.4); otherwise the one accounting
// for more of the cue does, and one more cell is enough. Where the best are
// equal, none is taken: the tie is held (the system contract's CON-10), and
// the cells they claim are contested. An assembly that is part of the others
// in a tie, as what they share, settles at that more general level. Each
// contest settles cue cells, and the next contest is over what is left. Cue
// cells no assembly accounts for are unexplained.
func (volume *Volume) Complete(cue CellSet) Result {
	result := Result{Asked: "complete", Volume: volume, Cue: cue, Version: volume.Version()}
	remaining := cue
	contested := emptyCellSet(volume)
	found := emptyCellSet(volume)
	for remaining.Count() > 0 {
		contest := volume.rivals(remaining)
		if len(contest) == 0 {
			break
		}
		step := Step{Volume: volume, Number: len(result.Steps) + 1, Open: remaining, Unexplained: emptyCellSet(volume)}
		for _, rival := range contest {
			step.Rivals = append(step.Rivals, volume.candidate(rival, cue))
		}
		completedBefore, tiesBefore := len(result.Completed), len(result.Ties)
		best := contest[:1]
		for _, other := range contest[1:] {
			if other.assembly.Fixed == best[0].assembly.Fixed && other.support == best[0].support {
				best = append(best, other)
			}
		}
		// Only assemblies that claim the same cue cells are rivals: the best
		// fall into groups that overlap, and each group is its own contest.
		settled := emptyCellSet(volume)
		for _, group := range overlapping(best, remaining) {
			claimed := emptyCellSet(volume)
			for _, candidate := range group {
				claimed = combine(claimed, candidate.assembly.Cells, func(left, right uint64) uint64 { return left | right })
			}
			claimed = combine(claimed, remaining, func(left, right uint64) uint64 { return left & right })
			settled = combine(settled, claimed, func(left, right uint64) uint64 { return left | right })

			// A part of the others is not their rival: it settles at its level.
			var wholes, parts []rival
			for _, candidate := range group {
				isPart := false
				for _, other := range group {
					if other.assembly != candidate.assembly && within(candidate.assembly.Cells, other.assembly.Cells) {
						isPart = true
					}
				}
				if isPart {
					parts = append(parts, candidate)
				} else {
					wholes = append(wholes, candidate)
				}
			}
			if len(wholes) == 1 {
				result.Completed = append(result.Completed, volume.candidate(wholes[0], cue))
				continue
			}
			for _, part := range parts {
				result.Completed = append(result.Completed, volume.candidate(part, cue))
			}
			var tie []Candidate
			for _, whole := range wholes {
				tie = append(tie, volume.candidate(whole, cue))
			}
			result.Ties = append(result.Ties, tie)
			contested = combine(contested, claimed, func(left, right uint64) uint64 { return left | right })
		}
		remaining = combine(remaining, settled, func(left, right uint64) uint64 { return left &^ right })
		step.Won = append([]Candidate(nil), result.Completed[completedBefore:]...)
		step.Ties = append([][]Candidate(nil), result.Ties[tiesBefore:]...)
		for _, won := range step.Won {
			found = combine(found, won.Assembly.Cells, func(left, right uint64) uint64 { return left | right })
		}
		step.Found, step.Contested, step.Left = found, contested, remaining
		result.Steps = append(result.Steps, step)
	}
	if remaining.Count() > 0 {
		result.Steps = append(result.Steps, Step{Volume: volume, Number: len(result.Steps) + 1, Open: remaining,
			Unexplained: remaining, Found: found, Contested: contested, Left: emptyCellSet(volume)})
	}
	for index := range result.Steps {
		result.Steps[index].Of = len(result.Steps)
	}
	result.Heat = Heat{volume: volume, Unexplained: remaining, Contested: contested}
	return result
}

// Touch gives every assembly a cue reaches, ranked by how much of each it
// covers (chapter 8.2). Nothing competes, so touching holds no ties. Cue
// cells no assembly reaches are unexplained.
func (volume *Volume) Touch(cue CellSet) Result {
	result := Result{Asked: "touch", Volume: volume, Cue: cue, Version: volume.Version()}
	reached := volume.rivals(cue)
	sort.SliceStable(reached, func(first, second int) bool {
		// covered share, compared exactly: support / size
		a, b := reached[first], reached[second]
		return a.support*b.assembly.Cells.Count() > b.support*a.assembly.Cells.Count()
	})
	explained := emptyCellSet(volume)
	for _, candidate := range reached {
		result.Completed = append(result.Completed, volume.candidate(candidate, cue))
		explained = combine(explained, candidate.assembly.Cells, func(left, right uint64) uint64 { return left | right })
	}
	result.Heat = Heat{volume: volume, Unexplained: combine(cue, explained, func(left, right uint64) uint64 { return left &^ right }),
		Contested: emptyCellSet(volume)}
	return result
}

// overlapping splits candidates into groups whose claims on the cells overlap,
// each candidate with every other it shares a claimed cell with, directly or
// through others. Groups keep the order of their first candidate.
func overlapping(candidates []rival, cells CellSet) [][]rival {
	claims := make([]CellSet, len(candidates))
	for index, candidate := range candidates {
		claims[index] = combine(candidate.assembly.Cells, cells, func(left, right uint64) uint64 { return left & right })
	}
	group := make([]int, len(candidates))
	for index := range group {
		group[index] = index
	}
	var find func(int) int
	find = func(index int) int {
		for group[index] != index {
			index = group[index]
		}
		return index
	}
	for first := range candidates {
		for second := first + 1; second < len(candidates); second++ {
			if combine(claims[first], claims[second], func(left, right uint64) uint64 { return left & right }).Count() > 0 {
				group[find(second)] = find(first)
			}
		}
	}
	var groups [][]rival
	position := map[int]int{}
	for index, candidate := range candidates {
		root := find(index)
		if at, seen := position[root]; seen {
			groups[at] = append(groups[at], candidate)
			continue
		}
		position[root] = len(groups)
		groups = append(groups, []rival{candidate})
	}
	return groups
}

// rivals gives the assemblies that account for some of the cells, strongest
// first: fixed before not, then by support, then in the order written.
// Assemblies written with the same cells say the same thing, so only the
// first of them stands.
func (volume *Volume) rivals(cells CellSet) []rival {
	var found []rival
	for _, assembly := range volume.structure {
		support := combine(assembly.Cells, cells, func(left, right uint64) uint64 { return left & right }).Count()
		if support == 0 {
			continue
		}
		duplicate := false
		for _, earlier := range found {
			if sameCells(earlier.assembly.Cells, assembly.Cells) {
				duplicate = true
			}
		}
		if !duplicate {
			found = append(found, rival{assembly: assembly, support: support})
		}
	}
	sort.SliceStable(found, func(first, second int) bool {
		a, b := found[first], found[second]
		if a.assembly.Fixed != b.assembly.Fixed {
			return a.assembly.Fixed
		}
		return a.support > b.support
	})
	return found
}

func (volume *Volume) candidate(chosen rival, cue CellSet) Candidate {
	given := combine(chosen.assembly.Cells, cue, func(left, right uint64) uint64 { return left & right }).Count()
	return Candidate{Assembly: chosen.assembly, Given: given, Recalled: chosen.assembly.Cells.Count() - given, Support: chosen.support}
}

// counted gives a count with the word for one or for many: "1 cell".
func counted(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}
