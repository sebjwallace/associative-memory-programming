package amt

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// A picture of a volume shows every cell in a grid, numbered from 1 along
// each row, with the index of each row's first cell beside it. When a cell
// set is shown, its cells are marked. Small volumes get two characters a cell
// (a mark and a space); larger ones get half a character, two cells stacked
// in one, so that hundreds of cells fit in a small pane.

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

// niceColumns are the row lengths a grid may use: round numbers, so that the
// index of any cell is easy to find from its row's first index.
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
// columns and height rows: a title, a line saying what is shown, the grid,
// and a line saying how to read it.
func picture(name string, volume *value.Volume, cells *value.CellSet, width, height int) []string {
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

	gridRows := height - len(lines) - 1 // one line is kept for how to read the grid
	gutter := len(fmt.Sprint(volume.Size)) + 1
	if gridRows < 1 || width-gutter < 4 {
		return lines
	}
	grid, legend := drawGrid(name, volume, cells, width-gutter, gridRows, gutter)
	return append(append(lines, grid...), legend)
}

// layout picks a grid for size cells in the room given: the number of cells
// on each row, and whether two rows of cells share each line of text.
func layout(size, width, rows int) (columns int, stacked bool, fits bool) {
	target := math.Sqrt(float64(size))
	best := func(cellWidth, cellsPerLine int) int {
		chosen := 0
		for _, candidate := range append(niceColumns, size) {
			if candidate > size || candidate*cellWidth > width {
				continue
			}
			lines := (size + candidate - 1) / candidate
			lines = (lines + cellsPerLine - 1) / cellsPerLine
			if lines > rows {
				continue
			}
			if chosen == 0 || math.Abs(float64(candidate)-target) < math.Abs(float64(chosen)-target) {
				chosen = candidate
			}
		}
		return chosen
	}
	if chosen := best(2, 1); chosen > 0 {
		return chosen, false, true
	}
	if chosen := best(1, 2); chosen > 0 {
		return chosen, true, true
	}
	// Too many cells for the room: draw as much as fits, as widely as fits.
	columns = 1
	for _, candidate := range niceColumns {
		if candidate <= width && candidate <= size {
			columns = candidate
		}
	}
	return columns, true, false
}

// drawGrid draws the cells, and says how to read what it drew.
func drawGrid(name string, volume *value.Volume, cells *value.CellSet, width, rows, gutter int) ([]string, string) {
	columns, stacked, fits := layout(volume.Size, width, rows)
	has := func(index int) bool { return cells != nil && cells.Has(index) }
	label := func(index int) string {
		return pictureNoteStyle.Render(fmt.Sprintf("%*d ", gutter-1, index))
	}
	inName := pictureNoteStyle.Render(" in " + name + "  ")

	var lines []string
	if !stacked {
		for first := 1; first <= volume.Size && len(lines) < rows; first += columns {
			var line strings.Builder
			line.WriteString(label(first))
			for index := first; index < first+columns && index <= volume.Size; index++ {
				if has(index) {
					line.WriteString(inSetStyle.Render(cellInSet) + " ")
				} else {
					line.WriteString(outSetStyle.Render(cellOutSet) + " ")
				}
			}
			lines = append(lines, line.String())
		}
		legend := outSetStyle.Render(cellOutSet) + pictureNoteStyle.Render(" a cell")
		if cells != nil {
			legend = inSetStyle.Render(cellInSet) + inName + legend
		}
		return lines, legend
	}

	// Two rows of cells to a line: the upper half of each character is a cell
	// of the upper row, and the lower half the cell below it. With colour, the
	// colour of each half says whether its cell is in; without, the shape does.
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
	shown := 0
	for first := 1; first <= volume.Size && len(lines) < rows; first += 2 * columns {
		var line strings.Builder
		line.WriteString(label(first))
		for offset := 0; offset < columns && first+offset <= volume.Size; offset++ {
			upper, lower := first+offset, first+columns+offset
			if plain {
				line.WriteString(map[[2]bool]string{
					{true, true}: "█", {true, false}: "▀", {false, true}: "▄", {false, false}: " ",
				}[[2]bool{has(upper), has(lower)}])
				continue
			}
			upperColour, _ := colour(upper)
			style := lipgloss.NewStyle().Foreground(upperColour)
			if lowerColour, exists := colour(lower); exists {
				style = style.Background(lowerColour)
			}
			line.WriteString(style.Render("▀"))
		}
		lines = append(lines, line.String())
		shown = min(volume.Size, first+2*columns-1)
	}

	legend := fmt.Sprintf("two rows to a line, %d cells a row", columns)
	switch {
	case plain && cells != nil:
		legend = "▀ upper cell" + " in " + name + ", ▄ lower, █ both: " + legend
	case cells != nil:
		legend = inSetStyle.Render("▀") + inName + outSetStyle.Render("▀") + pictureNoteStyle.Render(" a cell: ") + legend
	}
	if !fits {
		legend = fmt.Sprintf("cells 1–%d of %d (the rest don't fit here): ", shown, volume.Size) + legend
	}
	return lines, pictureNoteStyle.Render(legend)
}
