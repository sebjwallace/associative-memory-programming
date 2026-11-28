package amt

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// A picture shows a volume or a space, and marks the cells of a cell set.
//
//   - A volume has no shape: it is a line of cells, folded into rows to fit,
//     and the picture says so, since cells above and below each other are not
//     neighbours.
//   - A space is drawn at its shape: across along the rows, down the side,
//     and deep one layer at a time. A space whose points hold one cell each is
//     drawn as pixels, a point to a pixel. A space whose points hold several
//     cells is drawn a character to a point, showing which value each point
//     holds: through its palette, so a page reads as its text.
//
// Pixels (the default look) put two rows in each line of text, since a
// character is about twice as tall as it is wide; dots (z) give each unit a
// mark and a space, larger, for counting along a row.

type look int

const (
	pixelLook look = iota
	dotLook
)

func (current look) other() look {
	if current == pixelLook {
		return dotLook
	}
	return pixelLook
}

const (
	cellInSet     = "●"
	cellOutSet    = "·"
	emptyPoint    = "·"
	severalValues = "◆"
)

// defaultGlyphs draw the values of a space with no palette, by position.
const defaultGlyphs = "123456789abcdefghijklmnopqrstuvwxyz"

var (
	// The cells of the set in a light sky blue (256-colour 117; a terminal of
	// 16 colours shows its nearest), every other cell in the terminal's own
	// black (in most dark themes a little lighter than the background, so a
	// grid's outline still shows).
	inSetColour  = lipgloss.Color("117") // the cells of the set
	outSetColour = lipgloss.Color("0")   // the other cells
	hotColour    = lipgloss.Color("203") // cells with heat: what doesn't fit
	openColour   = lipgloss.Color("221") // cue cells a completion hasn't settled yet

	pictureTitleStyle = lipgloss.NewStyle().Bold(true)
	pictureNoteStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	inSetStyle        = lipgloss.NewStyle().Foreground(inSetColour).Bold(true)
	outSetStyle       = lipgloss.NewStyle().Foreground(outSetColour)
	severalStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	hotStyle          = lipgloss.NewStyle().Foreground(hotColour).Bold(true)
)

const (
	hotCell  = "◆"
	openCell = "○"
)

// niceColumns are the row lengths a line of cells may be folded into: round
// numbers, so the index of any cell is easy to find from its row's first.
var niceColumns = []int{4, 5, 8, 10, 16, 20, 25, 32, 40, 50, 64, 80, 100, 128, 160, 200, 256}

// drawing is what a picture shows: a volume or space, the cells marked in it,
// and what to call them.
type drawing struct {
	title   string // the name of what is drawn
	marks   string // what the marked cells are, for the legend: "apple", "its structure"
	caption string // a line saying what is shown; empty to describe the cells
	holder  value.Holder
	cells   *value.CellSet // the cells marked, if any
	hot     *value.CellSet // cells with heat, drawn over the rest, if any
	open    *value.CellSet // cue cells a completion hasn't settled yet, if any
}

// pictured gives what a value draws as, if it is drawn: a volume or space, a
// cell set or an assembly. A volume is drawn with its structure as it was at
// the version given: the cells its assemblies bind.
func pictured(name string, shown value.Value, version int) (drawing, bool) {
	switch shown := shown.(type) {
	case *value.Volume:
		structure := shown.Structure(version)
		if len(structure) == 0 {
			return drawing{title: name, marks: "in " + name, holder: shown}, true
		}
		covered := structure[0].Cells
		for _, assembly := range structure[1:] {
			joined, _ := value.Binary(value.Add, covered, assembly.Cells)
			covered = joined.(value.CellSet)
		}
		return drawing{title: name, marks: "in its structure", holder: shown, cells: &covered,
			caption: fmt.Sprintf("%s binding %d of its %d cells", counted(len(structure), "assembly", "assemblies"),
				covered.Count(), shown.Size)}, true
	case *value.Space:
		return drawing{title: name, marks: "in " + name, holder: shown}, true
	case value.CellSet:
		return drawing{title: name, marks: "in " + name, holder: shown.Holder(), cells: &shown}, true
	case value.Result:
		completed, heat := shown.Cells(), shown.Heat.Cells()
		marks := "what it found"
		return drawing{title: name, marks: marks, holder: shown.Volume, cells: &completed, hot: &heat,
			caption: shown.Show()}, true
	case value.Heat:
		heat := shown.Cells()
		return drawing{title: name, marks: name, holder: shown.Volume(), hot: &heat,
			caption: counted(shown.Total(), "cell", "cells") + " with heat: " + shown.Show()}, true
	case value.Step:
		heat := combine(shown.Contested, shown.Unexplained)
		open, found := shown.Left, shown.Found
		return drawing{title: fmt.Sprintf("completion, step %d of %d", shown.Number, shown.Of), marks: "found so far",
			holder: shown.Volume, cells: &found, hot: &heat, open: &open, caption: shown.Show()}, true
	case *value.Assembly:
		fixed := ""
		if shown.Fixed {
			fixed = ", fixed"
		}
		return drawing{title: name, marks: "in " + name, holder: shown.Volume(), cells: &shown.Cells,
			caption: fmt.Sprintf("assembly %d of %s: %s%s, %s", shown.Number, shown.Volume().Name,
				counted(shown.Cells.Count(), "cell", "cells"), fixed, shown.Source.Show())}, true
	}
	return drawing{}, false
}

// picture draws a volume or space, and a cell set's cells in it, in at most
// width columns and height rows: a title, a line saying what is shown, the
// grid, a legend, and notes on how to read it. A three-dimensional space is
// drawn one layer at a time; layer counts from 1.
func picture(drawn drawing, width, height int, chosen look, layer int) []string {
	name, holder, cells := drawn.marks, drawn.holder, drawn.cells
	caption := drawn.caption
	if caption == "" {
		caption = describeHolder(holder, cells)
	}
	lines := []string{pictureTitleStyle.Render(drawn.title), caption}
	room := height - len(lines) - 3 // a legend and two lines of notes are kept for how to read the grid
	if room < 1 || width < 8 {
		return lines
	}
	var grid []string
	var legend string
	var notes []string
	// Heat first, then what is still open, then the cells marked: where
	// they overlap, the first is drawn, since that is where attention belongs.
	var marks []mark
	within := func(cells *value.CellSet) func(int) bool {
		return func(unit int) bool { return cells.Has(unit) }
	}
	if drawn.hot != nil {
		marks = append(marks, mark{within(drawn.hot), hotColour, hotCell, "heat"})
	}
	if drawn.open != nil {
		marks = append(marks, mark{within(drawn.open), openColour, openCell, "still open"})
	}
	if cells != nil {
		marks = append(marks, mark{within(cells), inSetColour, cellInSet, name})
	}
	switch holder := holder.(type) {
	case *value.Volume:
		layout := lineLayout(holder.Size, width, room, chosen, "a line of cells with no shape")
		grid, legend = layout.drawMarks(marks)
		notes = layout.notes
	case *value.Space:
		if holder.Capacity == 1 {
			layout := spaceLayout(holder, width, room, chosen, layer, true)
			grid, legend = layout.drawMarks(marks)
			notes = layout.notes
		} else {
			layout := spaceLayout(holder, width, room, chosen, layer, false)
			var crowded int
			grid, legend, crowded = layout.drawValues(holder, cells)
			notes = layout.notes
			if crowded > 0 {
				notes = append([]string{counted(crowded, "point holds", "points hold") +
					" more values than its density lets be active at once"}, notes...)
			}
		}
	}
	notes = append(notes, "z to "+map[look]string{pixelLook: "enlarge", dotLook: "shrink"}[chosen])
	lines = append(append(lines, grid...), legend)
	return append(lines, wrapNotes(notes, width, 2)...)
}

// describeHolder says, in a line, what a picture shows.
func describeHolder(holder value.Holder, cells *value.CellSet) string {
	if cells != nil {
		described := fmt.Sprintf("%d of %d cells of %s", cells.Count(), holder.CellCount(), holder.HolderName())
		if space, isSpace := holder.(*value.Space); isSpace && space.Capacity > 1 {
			points := 0
			for point := 1; point <= space.Points(); point++ {
				for position := 1; position <= space.Capacity; position++ {
					if cells.Has(space.Cell(point, position)) {
						points++
						break
					}
				}
			}
			described += ", at " + counted(points, "point", "points")
		}
		return described
	}
	switch holder := holder.(type) {
	case *value.Volume:
		density := value.Percent(holder.Lowest)
		if holder.Lowest.Cmp(holder.Highest) != 0 {
			density += " to " + value.Percent(holder.Highest)
		}
		return fmt.Sprintf("%s, density %s: at most %d active at once", counted(holder.Size, "cell", "cells"), density, holder.MostActive())
	case *value.Space:
		holds := fmt.Sprintf("%d cells each", holder.Capacity)
		if holder.Capacity == 1 {
			holds = "1 cell each"
		}
		if holder.Palette != nil {
			holds += ", from its palette"
		}
		return fmt.Sprintf("%s points, %s, density %s per point", value.ShowShape(holder.Shape), holds, holder.DensityText())
	}
	return ""
}

// counted gives a count with the word for one or for many: "1 point".
func counted(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}

// wrapNotes joins notes with dots into lines no wider than width, at most
// lines of them.
func wrapNotes(notes []string, width, lines int) []string {
	var wrapped []string
	current := ""
	for _, note := range notes {
		switch {
		case current == "":
			current = note
		case lipgloss.Width(current+" · "+note) <= width:
			current += " · " + note
		default:
			wrapped = append(wrapped, current)
			current = note
		}
	}
	if current != "" {
		wrapped = append(wrapped, current)
	}
	for index := range wrapped {
		wrapped[index] = pictureNoteStyle.Render(wrapped[index])
	}
	if len(wrapped) > lines {
		wrapped = wrapped[:lines]
	}
	return wrapped
}

// grid is how units are laid out to be drawn: the cells of a volume, or the
// points of a space. Units count from 1; as many rows as fit are shown.
type grid struct {
	columns      int // units along each row
	rows         int // rows in the grid
	offset       int // units before the grid's first: a layer of a 3D space starts further in
	units        int // units in the grid
	shownColumns int
	shownRows    int
	look         look
	gutter       int               // the width of the row labels and a space
	rowLabel     func(row int) int // the number beside a row, counted from 0
	notes        []string          // how the units are laid out
}

// unit gives the unit at a row and column of the grid, both counted from 0,
// and whether there is one there.
func (layout grid) unit(row, column int) (int, bool) {
	inGrid := row*layout.columns + column
	return layout.offset + inGrid + 1, column < layout.columns && row < layout.rows && inGrid < layout.units
}

// lineLayout folds a line of units into rows of a round length, as close to
// square as fits. It is for what has no shape.
func lineLayout(units, width, lines int, chosen look, what string) grid {
	cellWidth, rowsPerLine := 1, 2
	if chosen == dotLook {
		cellWidth, rowsPerLine = 2, 1
	}
	gutter := len(fmt.Sprint(units)) + 1
	room := width - gutter
	target := math.Sqrt(float64(units))
	columns := 0
	for _, candidate := range append(append([]int(nil), niceColumns...), units) {
		if candidate > units || candidate*cellWidth > room {
			continue
		}
		if rows := (units + candidate - 1) / candidate; (rows+rowsPerLine-1)/rowsPerLine > lines {
			continue
		}
		if columns == 0 || math.Abs(float64(candidate)-target) < math.Abs(float64(columns)-target) {
			columns = candidate
		}
	}
	if columns == 0 {
		// Too many for the room: as wide as fits, and as much as fits.
		columns = 1
		for _, candidate := range niceColumns {
			if candidate*cellWidth <= room && candidate <= units {
				columns = candidate
			}
		}
	}
	rows := (units + columns - 1) / columns
	layout := grid{columns: columns, rows: rows, units: units, look: chosen, gutter: gutter,
		shownColumns: columns, shownRows: min(rows, lines*rowsPerLine),
		rowLabel: func(row int) int { return row*columns + 1 }}
	layout.notes = append(layout.notes, fmt.Sprintf("%s, %d to a row", what, columns))
	if layout.shownRows < rows {
		layout.notes = append(layout.notes, fmt.Sprintf("1–%d of %d fit here", layout.shownRows*columns, units))
	}
	return layout
}

// spaceLayout lays out a space's points at its shape. As pixels, two rows of
// points share a line when each point is one cell; a point holding several
// values takes a whole character.
func spaceLayout(space *value.Space, width, lines int, chosen look, layer int, pixels bool) grid {
	cellWidth, rowsPerLine := 1, 1
	if chosen == dotLook {
		cellWidth = 2
	} else if pixels {
		rowsPerLine = 2
	}
	shape := space.Shape
	if len(shape) > 3 {
		layout := lineLayout(space.Points(), width, lines, chosen,
			fmt.Sprintf("%d dimensions can't be drawn yet: a line of points", len(shape)))
		if !pixels {
			layout.shownRows = min(layout.rows, lines)
		}
		return layout
	}
	across, down := shape[0], 1
	if len(shape) > 1 {
		down = shape[1]
	}
	layout := grid{columns: across, rows: down, units: across * down, look: chosen,
		gutter: len(fmt.Sprint(down)) + 1, rowLabel: func(row int) int { return row + 1 }}
	if len(shape) == 1 {
		layout.notes = append(layout.notes, fmt.Sprintf("a line of %d points", across))
	} else {
		layout.notes = append(layout.notes, fmt.Sprintf("%d across, %d down", across, down))
	}
	if len(shape) == 3 {
		layer = max(1, min(layer, shape[2]))
		layout.offset = (layer - 1) * across * down
		layout.notes = append(layout.notes, fmt.Sprintf("layer %d of %d deep: [ and ] change layer", layer, shape[2]))
	}
	layout.shownColumns = min(across, (width-layout.gutter)/cellWidth)
	layout.shownRows = min(down, lines*rowsPerLine)
	if layout.shownColumns < across || layout.shownRows < down {
		layout.notes = append(layout.notes, fmt.Sprintf("%d by %d of it fit here", layout.shownColumns, layout.shownRows))
	}
	return layout
}

func (layout grid) label(row int) string {
	return pictureNoteStyle.Render(fmt.Sprintf("%*d ", layout.gutter-1, layout.rowLabel(row)))
}

// mark is one kind of marked cell in a picture: which cells, and how they
// look. Where marks overlap, the first that holds a cell is the one drawn.
type mark struct {
	has    func(unit int) bool
	colour lipgloss.Color
	glyph  string // in the dots, so each kind can be told apart without colour
	name   string // for the legend
}

// drawMarks draws units under their marks, or as plain cells: pixels, or dots.
func (layout grid) drawMarks(marks []mark) ([]string, string) {
	markOf := func(unit int) (mark, bool) {
		for _, candidate := range marks {
			if candidate.has(unit) {
				return candidate, true
			}
		}
		return mark{}, false
	}
	if layout.look == dotLook {
		var lines []string
		for row := 0; row < layout.shownRows; row++ {
			var line strings.Builder
			line.WriteString(layout.label(row))
			for column := 0; column < layout.shownColumns; column++ {
				unit, exists := layout.unit(row, column)
				if !exists {
					continue
				}
				if marked, found := markOf(unit); found {
					line.WriteString(lipgloss.NewStyle().Foreground(marked.colour).Bold(true).Render(marked.glyph) + " ")
				} else {
					line.WriteString(outSetStyle.Render(cellOutSet) + " ")
				}
			}
			lines = append(lines, line.String())
		}
		var legend string
		for _, marked := range marks {
			legend += lipgloss.NewStyle().Foreground(marked.colour).Bold(true).Render(marked.glyph) +
				pictureNoteStyle.Render(" "+marked.name+"  ")
		}
		return lines, legend + outSetStyle.Render(cellOutSet) + pictureNoteStyle.Render(" a cell")
	}

	colour := func(unit int) lipgloss.Color {
		if marked, found := markOf(unit); found {
			return marked.colour
		}
		return outSetColour
	}
	marked := func(unit int) bool { _, found := markOf(unit); return found }
	if lipgloss.ColorProfile() == termenv.Ascii {
		legend := pictureNoteStyle.Render("two to a character, one above the other")
		if len(marks) == 1 {
			legend = pictureNoteStyle.Render(marks[0].name + ": ▀ upper, ▄ lower, █ both")
		} else if len(marks) > 1 {
			legend = pictureNoteStyle.Render("marked cells: ▀ upper, ▄ lower, █ both; which kind shows in colour, or in the dots (z)")
		}
		return layout.pixels(marked, colour), legend
	}
	var legend string
	for _, kind := range marks {
		legend += lipgloss.NewStyle().Foreground(kind.colour).Render("■") + pictureNoteStyle.Render(" "+kind.name+"  ")
	}
	return layout.pixels(marked, colour), legend + outSetStyle.Render("■") + pictureNoteStyle.Render(" a cell")
}

// pixels draws two rows of units to each line of text: the upper half of each
// character is a unit of the upper row, and the lower half the unit below it.
// With colour, the colour of each half says how its unit is marked; without,
// the shape of the character says whether it is.
func (layout grid) pixels(marked func(int) bool, colour func(int) lipgloss.Color) []string {
	plain := lipgloss.ColorProfile() == termenv.Ascii
	var lines []string
	for row := 0; row < layout.shownRows; row += 2 {
		var line strings.Builder
		line.WriteString(layout.label(row))
		for column := 0; column < layout.shownColumns; column++ {
			upper, upperExists := layout.unit(row, column)
			if !upperExists {
				break
			}
			lower, lowerExists := layout.unit(row+1, column)
			lowerExists = lowerExists && row+1 < layout.shownRows
			if plain {
				line.WriteString(map[[2]bool]string{
					{true, true}: "█", {true, false}: "▀", {false, true}: "▄", {false, false}: " ",
				}[[2]bool{marked(upper), lowerExists && marked(lower)}])
				continue
			}
			style := lipgloss.NewStyle().Foreground(colour(upper))
			if lowerExists {
				style = style.Background(colour(lower))
			}
			line.WriteString(style.Render("▀"))
		}
		lines = append(lines, line.String())
	}
	return lines
}

// drawValues draws a space whose points hold several values: a character to a
// point, for the value the cell set holds there. A point with none is empty;
// a point with several is marked, never shown as one of them. It also gives
// how many points hold more values than the density lets be active at once.
func (layout grid) drawValues(space *value.Space, cells *value.CellSet) ([]string, string, int) {
	glyph := func(position int) string {
		if space.Palette != nil {
			return space.Palette.Entry(position)
		}
		if position <= len(defaultGlyphs) {
			return defaultGlyphs[position-1 : position]
		}
		return "+"
	}
	held := func(point int) []int {
		if cells == nil {
			return nil
		}
		var positions []int
		for position := 1; position <= space.Capacity; position++ {
			if cells.Has(space.Cell(point, position)) {
				positions = append(positions, position)
			}
		}
		return positions
	}
	crowded := 0
	if cells != nil {
		for point := 1; point <= space.Points(); point++ {
			if len(held(point)) > space.Highest {
				crowded++
			}
		}
	}

	var lines []string
	for row := 0; row < layout.shownRows; row++ {
		var line strings.Builder
		line.WriteString(layout.label(row))
		for column := 0; column < layout.shownColumns; column++ {
			point, exists := layout.unit(row, column)
			if !exists {
				break
			}
			switch positions := held(point); len(positions) {
			case 0:
				line.WriteString(outSetStyle.Render(emptyPoint))
			case 1:
				line.WriteString(inSetStyle.Render(glyph(positions[0])))
			default:
				line.WriteString(severalStyle.Render(severalValues))
			}
			if layout.look == dotLook {
				line.WriteString(" ")
			}
		}
		lines = append(lines, line.String())
	}
	legend := outSetStyle.Render(emptyPoint) + pictureNoteStyle.Render(" empty  ") +
		severalStyle.Render(severalValues) + pictureNoteStyle.Render(" several values")
	if space.Palette == nil {
		legend = pictureNoteStyle.Render(fmt.Sprintf("values by position, 1 to %d  ", space.Capacity)) + legend
	}
	return lines, legend, crowded
}

// combine joins two cell sets of the same volume.
func combine(first, second value.CellSet) value.CellSet {
	joined, _ := value.Binary(value.Add, first, second)
	return joined.(value.CellSet)
}
