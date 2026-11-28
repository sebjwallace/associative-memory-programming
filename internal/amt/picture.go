package amt

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// A picture of a volume shows every cell, and marks the cells of a cell set.
// It has two looks:
//
//   - pixels (the default): one cell is one pixel. A character is about twice
//     as tall as it is wide, so each character holds two cells, one above the
//     other, and a 64 by 32 grid fits in 64 columns and 16 lines.
//   - dots: one cell is a mark and a space, with room to count cells along a
//     row. Larger, for reading individual cells.
//
// A volume without a shape is a line of cells, numbered from 1. It is drawn
// wrapped into rows to fit, and says so: the rows are only a way of fitting it
// on the screen, and cells above and below each other aren't neighbours.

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
	cellInSet  = "●"
	cellOutSet = "·"
)

var (
	inSetColour  = lipgloss.Color("3") // the cells of the set
	outSetColour = lipgloss.Color("8") // the volume's other cells

	pictureTitleStyle = lipgloss.NewStyle().Bold(true)
	pictureNoteStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	inSetStyle        = lipgloss.NewStyle().Foreground(inSetColour).Bold(true)
	outSetStyle       = lipgloss.NewStyle().Foreground(outSetColour)
)

// niceColumns are the row lengths a wrapped line of cells may use: round
// numbers, so the index of any cell is easy to find from its row's first.
var niceColumns = []int{4, 5, 8, 10, 16, 20, 25, 32, 40, 50, 64, 80, 100, 128, 160, 200, 256}

// pictured gives what a value draws as: the volume, and the cell set if it is
// one. Values that aren't drawn give nil.
func pictured(shown value.Value) (*value.Volume, *value.CellSet) {
	switch shown := shown.(type) {
	case *value.Volume:
		return shown, nil
	case value.CellSet:
		return shown.Volume(), &shown
	}
	return nil, nil
}

// picture draws a volume, and a cell set's cells in it, in at most width
// columns and height rows: a title, a line saying what is shown, the cells,
// and two lines saying how to read them. A three-dimensional volume is drawn
// one layer at a time; layer counts from 1.
func picture(name string, volume *value.Volume, cells *value.CellSet, width, height int, chosen look, layer int) []string {
	lines := []string{pictureTitleStyle.Render(name)}
	if cells != nil {
		lines = append(lines, fmt.Sprintf("%d of %d cells of %s", cells.Count(), volume.Size, volume.Name))
	} else {
		density := value.Percent(volume.Lowest)
		if volume.Lowest.Cmp(volume.Highest) != 0 {
			density += " to " + value.Percent(volume.Highest)
		}
		lines = append(lines, fmt.Sprintf("%d cells, density %s: at most %d active at once", volume.Size, density, volume.MostActive()))
	}

	room := height - len(lines) - 3 // a legend and two lines of notes are kept for how to read the cells
	if room < 1 || width < 8 {
		return lines
	}
	layout := layOut(volume, width, room, chosen, layer)
	drawn, legend, notes := layout.draw(name, cells)
	lines = append(append(lines, drawn...), legend)
	return append(lines, wrapNotes(notes, width, 2)...)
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

// grid is how a volume's cells are laid out to be drawn: rows of cells, of
// which as many as fit are shown.
type grid struct {
	volume       *value.Volume
	columns      int // cells along each row
	rows         int // rows in the grid
	offset       int // cells before the grid's first: a layer of a 3D volume starts further in
	cells        int // cells in the grid
	shownColumns int
	shownRows    int
	look         look
	gutter       int               // the width of the row labels and a space
	rowLabel     func(row int) int // the number beside a row, counted from 0
	notes        []string          // how the cells are laid out
}

// layOut picks how to draw a volume in width columns and lines lines of text.
func layOut(volume *value.Volume, width, lines int, chosen look, layer int) grid {
	cellWidth, rowsPerLine := 1, 2
	if chosen == dotLook {
		cellWidth, rowsPerLine = 2, 1
	}
	shape := volume.Shape
	if len(shape) == 2 || len(shape) == 3 {
		// A shape is drawn as it is: across along the rows, down the side,
		// and deep one layer at a time.
		across, down := shape[0], shape[1]
		layout := grid{volume: volume, columns: across, rows: down, cells: across * down, look: chosen,
			gutter: len(fmt.Sprint(down)) + 1, rowLabel: func(row int) int { return row + 1 }}
		layout.notes = append(layout.notes, fmt.Sprintf("%d across, %d down", across, down))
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

	// A line of cells is folded into rows of a round length, as close to
	// square as fits.
	gutter := len(fmt.Sprint(volume.Size)) + 1
	room := width - gutter
	target := math.Sqrt(float64(volume.Size))
	columns := 0
	for _, candidate := range append(append([]int(nil), niceColumns...), volume.Size) {
		if candidate > volume.Size || candidate*cellWidth > room {
			continue
		}
		if rows := (volume.Size + candidate - 1) / candidate; (rows+rowsPerLine-1)/rowsPerLine > lines {
			continue
		}
		if columns == 0 || math.Abs(float64(candidate)-target) < math.Abs(float64(columns)-target) {
			columns = candidate
		}
	}
	if columns == 0 {
		// Too many cells for the room: as wide as fits, and as much as fits.
		columns = 1
		for _, candidate := range niceColumns {
			if candidate*cellWidth <= room && candidate <= volume.Size {
				columns = candidate
			}
		}
	}
	rows := (volume.Size + columns - 1) / columns
	layout := grid{volume: volume, columns: columns, rows: rows, cells: volume.Size, look: chosen, gutter: gutter,
		shownColumns: columns, shownRows: min(rows, lines*rowsPerLine),
		rowLabel: func(row int) int { return row*columns + 1 }}
	switch {
	case len(shape) == 1:
		layout.notes = append(layout.notes, fmt.Sprintf("a line of %d places, %d to a row", volume.Size, columns))
	case len(shape) > 3:
		layout.notes = append(layout.notes, fmt.Sprintf("%d dimensions can't be drawn yet: shown as a line, %d to a row",
			len(shape), columns))
	default:
		layout.notes = append(layout.notes, fmt.Sprintf("a line of cells with no shape, %d to a row", columns))
	}
	if layout.shownRows < rows {
		layout.notes = append(layout.notes, fmt.Sprintf("cells 1–%d of %d fit here", layout.shownRows*columns, volume.Size))
	}
	return layout
}

// index gives the index of the cell at a row and column of the grid, both
// counted from 0, and whether there is one there.
func (layout grid) index(row, column int) (int, bool) {
	inGrid := row*layout.columns + column
	return layout.offset + inGrid + 1, column < layout.columns && inGrid < layout.cells
}

// draw draws the cells, and says how to read what it drew: a legend, and
// notes on how the cells are laid out.
func (layout grid) draw(name string, cells *value.CellSet) ([]string, string, []string) {
	has := func(index int) bool { return cells != nil && cells.Has(index) }
	label := func(row int) string {
		return pictureNoteStyle.Render(fmt.Sprintf("%*d ", layout.gutter-1, layout.rowLabel(row)))
	}

	var lines []string
	var legend string
	if layout.look == dotLook {
		for row := 0; row < layout.shownRows; row++ {
			var line strings.Builder
			line.WriteString(label(row))
			for column := 0; column < layout.shownColumns; column++ {
				index, exists := layout.index(row, column)
				switch {
				case !exists:
				case has(index):
					line.WriteString(inSetStyle.Render(cellInSet) + " ")
				default:
					line.WriteString(outSetStyle.Render(cellOutSet) + " ")
				}
			}
			lines = append(lines, line.String())
		}
		legend = outSetStyle.Render(cellOutSet) + pictureNoteStyle.Render(" a cell")
		if cells != nil {
			legend = inSetStyle.Render(cellInSet) + pictureNoteStyle.Render(" in "+name+"  ") + legend
		}
	} else {
		lines = layout.pixels(has, label)
		legend = layout.pixelLegend(name, cells)
	}

	notes := append(append([]string(nil), layout.notes...), "z to "+map[look]string{pixelLook: "enlarge", dotLook: "shrink"}[layout.look])
	return lines, legend, notes
}

// pixels draws two rows of cells to each line of text: the upper half of each
// character is a cell of the upper row, and the lower half the cell below it.
// With colour, the colour of each half says whether its cell is in; without,
// the shape of the character does.
func (layout grid) pixels(has func(int) bool, label func(int) string) []string {
	plain := lipgloss.ColorProfile() == termenv.Ascii
	colour := func(index int) lipgloss.Color {
		if has(index) {
			return inSetColour
		}
		return outSetColour
	}
	var lines []string
	for row := 0; row < layout.shownRows; row += 2 {
		var line strings.Builder
		line.WriteString(label(row))
		for column := 0; column < layout.shownColumns; column++ {
			upper, upperExists := layout.index(row, column)
			if !upperExists {
				break
			}
			lower, lowerExists := layout.index(row+1, column)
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

func (layout grid) pixelLegend(name string, cells *value.CellSet) string {
	if lipgloss.ColorProfile() == termenv.Ascii {
		if cells == nil {
			return pictureNoteStyle.Render("two cells to a character, one above the other")
		}
		return pictureNoteStyle.Render("in " + name + ": ▀ upper cell, ▄ lower, █ both")
	}
	legend := outSetStyle.Render("■") + pictureNoteStyle.Render(" a cell")
	if cells != nil {
		legend = inSetStyle.Render("■") + pictureNoteStyle.Render(" in "+name+"  ") + legend
	}
	return legend
}
