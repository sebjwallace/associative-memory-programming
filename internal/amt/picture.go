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
// and a line saying how to read them.
func picture(name string, volume *value.Volume, cells *value.CellSet, width, height int, chosen look) []string {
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

	rows := height - len(lines) - 2 // two lines are kept for how to read the cells
	gutter := len(fmt.Sprint(volume.Size)) + 1
	if rows < 1 || width-gutter < 4 {
		return lines
	}
	grid := wrapLine(volume, width-gutter, rows, chosen)
	drawn, legend, notes := grid.draw(name, cells, gutter)
	return append(append(lines, drawn...), legend, notes)
}

// grid is how a volume's cells are laid out to be drawn.
type grid struct {
	volume  *value.Volume
	columns int  // cells along each row
	rows    int  // rows of cells that fit
	look    look // pixels or dots
	wrapped bool // a line of cells folded into rows, not a shape
}

// wrapLine lays out a volume without a shape: a line of cells, folded into
// rows of a round length, as close to square as fits.
func wrapLine(volume *value.Volume, width, lines int, chosen look) grid {
	cellWidth, rowsPerLine := 1, 2
	if chosen == dotLook {
		cellWidth, rowsPerLine = 2, 1
	}
	target := math.Sqrt(float64(volume.Size))
	columns := 0
	for _, candidate := range append(append([]int(nil), niceColumns...), volume.Size) {
		if candidate > volume.Size || candidate*cellWidth > width {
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
			if candidate*cellWidth <= width && candidate <= volume.Size {
				columns = candidate
			}
		}
	}
	return grid{volume: volume, columns: columns, rows: lines * rowsPerLine, look: chosen, wrapped: true}
}

// draw draws the cells, and says how to read what it drew: a legend, and
// notes on how the cells are laid out.
func (layout grid) draw(name string, cells *value.CellSet, gutter int) ([]string, string, string) {
	volume := layout.volume
	has := func(index int) bool { return cells != nil && cells.Has(index) }
	label := func(index int) string {
		return pictureNoteStyle.Render(fmt.Sprintf("%*d ", gutter-1, index))
	}
	inName := pictureNoteStyle.Render(" in " + name + "  ")
	totalRows := (volume.Size + layout.columns - 1) / layout.columns
	shownRows := min(totalRows, layout.rows)

	var lines []string
	var legend string
	if layout.look == dotLook {
		for row := 0; row < shownRows; row++ {
			first := row*layout.columns + 1
			var line strings.Builder
			line.WriteString(label(first))
			for index := first; index < first+layout.columns && index <= volume.Size; index++ {
				if has(index) {
					line.WriteString(inSetStyle.Render(cellInSet) + " ")
				} else {
					line.WriteString(outSetStyle.Render(cellOutSet) + " ")
				}
			}
			lines = append(lines, line.String())
		}
		legend = outSetStyle.Render(cellOutSet) + pictureNoteStyle.Render(" a cell")
		if cells != nil {
			legend = inSetStyle.Render(cellInSet) + inName + legend
		}
	} else {
		lines = layout.pixels(has, label, shownRows)
		legend = layout.pixelLegend(name, cells)
	}

	var notes []string
	if layout.wrapped {
		notes = append(notes, fmt.Sprintf("a line of cells, %d to a row", layout.columns))
	}
	if shownRows < totalRows {
		notes = append(notes, fmt.Sprintf("cells 1–%d of %d fit here", shownRows*layout.columns, volume.Size))
	}
	notes = append(notes, "z to "+map[look]string{pixelLook: "enlarge", dotLook: "shrink"}[layout.look])
	return lines, legend, pictureNoteStyle.Render(strings.Join(notes, " · "))
}

// pixels draws two rows of cells to each line of text: the upper half of each
// character is a cell of the upper row, and the lower half the cell below it.
// With colour, the colour of each half says whether its cell is in; without,
// the shape of the character does.
func (layout grid) pixels(has func(int) bool, label func(int) string, shownRows int) []string {
	volume := layout.volume
	plain := lipgloss.ColorProfile() == termenv.Ascii
	colour := func(index int) (lipgloss.Color, bool) {
		if index > volume.Size {
			return "", false
		}
		if has(index) {
			return inSetColour, true
		}
		return outSetColour, true
	}
	var lines []string
	for row := 0; row < shownRows; row += 2 {
		first := row*layout.columns + 1
		var line strings.Builder
		line.WriteString(label(first))
		for offset := 0; offset < layout.columns && first+offset <= volume.Size; offset++ {
			upper := first + offset
			lower := upper + layout.columns
			lowerShown := row+1 < shownRows
			if plain {
				line.WriteString(map[[2]bool]string{
					{true, true}: "█", {true, false}: "▀", {false, true}: "▄", {false, false}: " ",
				}[[2]bool{has(upper), lowerShown && has(lower)}])
				continue
			}
			upperColour, _ := colour(upper)
			style := lipgloss.NewStyle().Foreground(upperColour)
			if lowerColour, exists := colour(lower); exists && lowerShown {
				style = style.Background(lowerColour)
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
