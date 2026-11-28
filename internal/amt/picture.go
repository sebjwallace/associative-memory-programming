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
	inSetColour  = lipgloss.Color("3") // the cells of the set
	outSetColour = lipgloss.Color("8") // the other cells

	pictureTitleStyle = lipgloss.NewStyle().Bold(true)
	pictureNoteStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	inSetStyle        = lipgloss.NewStyle().Foreground(inSetColour).Bold(true)
	outSetStyle       = lipgloss.NewStyle().Foreground(outSetColour)
	severalStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
)

// niceColumns are the row lengths a line of cells may be folded into: round
// numbers, so the index of any cell is easy to find from its row's first.
var niceColumns = []int{4, 5, 8, 10, 16, 20, 25, 32, 40, 50, 64, 80, 100, 128, 160, 200, 256}

// pictured gives what a value draws as: the volume or space, and the cell set
// if it is one. Values that aren't drawn give nil.
func pictured(shown value.Value) (value.Holder, *value.CellSet) {
	switch shown := shown.(type) {
	case *value.Volume:
		return shown, nil
	case *value.Space:
		return shown, nil
	case value.CellSet:
		return shown.Holder(), &shown
	}
	return nil, nil
}

// picture draws a volume or space, and a cell set's cells in it, in at most
// width columns and height rows: a title, a line saying what is shown, the
// grid, a legend, and notes on how to read it. A three-dimensional space is
// drawn one layer at a time; layer counts from 1.
func picture(name string, holder value.Holder, cells *value.CellSet, width, height int, chosen look, layer int) []string {
	lines := []string{pictureTitleStyle.Render(name), describeHolder(holder, cells)}
	room := height - len(lines) - 3 // a legend and two lines of notes are kept for how to read the grid
	if room < 1 || width < 8 {
		return lines
	}
	var drawn []string
	var legend string
	var notes []string
	switch holder := holder.(type) {
	case *value.Volume:
		layout := lineLayout(holder.Size, width, room, chosen, "a line of cells with no shape")
		drawn, legend = layout.drawMarks(name, func(index int) bool { return cells != nil && cells.Has(index) }, cells != nil)
		notes = layout.notes
	case *value.Space:
		if holder.Capacity == 1 {
			layout := spaceLayout(holder, width, room, chosen, layer, true)
			drawn, legend = layout.drawMarks(name, func(point int) bool { return cells != nil && cells.Has(point) }, cells != nil)
			notes = layout.notes
		} else {
			layout := spaceLayout(holder, width, room, chosen, layer, false)
			var crowded int
			drawn, legend, crowded = layout.drawValues(holder, cells)
			notes = layout.notes
			if crowded > 0 {
				notes = append([]string{counted(crowded, "point holds", "points hold") +
					" more values than its density lets be active at once"}, notes...)
			}
		}
	}
	notes = append(notes, "z to "+map[look]string{pixelLook: "enlarge", dotLook: "shrink"}[chosen])
	lines = append(append(lines, drawn...), legend)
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
		return fmt.Sprintf("%d cells, density %s: at most %d active at once", holder.Size, density, holder.MostActive())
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

// drawMarks draws units that are in a set or not: pixels, or dots.
func (layout grid) drawMarks(name string, has func(unit int) bool, marking bool) ([]string, string) {
	if layout.look == dotLook {
		var lines []string
		for row := 0; row < layout.shownRows; row++ {
			var line strings.Builder
			line.WriteString(layout.label(row))
			for column := 0; column < layout.shownColumns; column++ {
				unit, exists := layout.unit(row, column)
				switch {
				case !exists:
				case has(unit):
					line.WriteString(inSetStyle.Render(cellInSet) + " ")
				default:
					line.WriteString(outSetStyle.Render(cellOutSet) + " ")
				}
			}
			lines = append(lines, line.String())
		}
		legend := outSetStyle.Render(cellOutSet) + pictureNoteStyle.Render(" a cell")
		if marking {
			legend = inSetStyle.Render(cellInSet) + pictureNoteStyle.Render(" in "+name+"  ") + legend
		}
		return lines, legend
	}
	return layout.pixels(has), pixelLegend(name, marking)
}

// pixels draws two rows of units to each line of text: the upper half of each
// character is a unit of the upper row, and the lower half the unit below it.
// With colour, the colour of each half says whether its unit is in; without,
// the shape of the character does.
func (layout grid) pixels(has func(int) bool) []string {
	plain := lipgloss.ColorProfile() == termenv.Ascii
	colour := func(unit int) lipgloss.Color {
		if has(unit) {
			return inSetColour
		}
		return outSetColour
	}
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
				}[[2]bool{has(upper), lowerExists && has(lower)}])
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

func pixelLegend(name string, marking bool) string {
	if lipgloss.ColorProfile() == termenv.Ascii {
		if !marking {
			return pictureNoteStyle.Render("two to a character, one above the other")
		}
		return pictureNoteStyle.Render("in " + name + ": ▀ upper, ▄ lower, █ both")
	}
	legend := outSetStyle.Render("■") + pictureNoteStyle.Render(" a cell")
	if marking {
		legend = inSetStyle.Render("■") + pictureNoteStyle.Render(" in "+name+"  ") + legend
	}
	return legend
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
