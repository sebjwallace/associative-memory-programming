// amt is Associative Memory Terminal: the environment people use to write,
// run and look into AMP programs.
//
//	amt <file.amp>
package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebjwallace/associative-memory-programming/internal/amt"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: amt <file.amp>")
		os.Exit(2)
	}
	editor, openError := amt.Open(os.Args[1])
	if openError != nil {
		fmt.Fprintf(os.Stderr, "amt: can't open %s: %v\n", os.Args[1], openError)
		os.Exit(1)
	}
	program := tea.NewProgram(editor, tea.WithAltScreen())
	if _, runError := program.Run(); runError != nil {
		fmt.Fprintf(os.Stderr, "amt: %v\n", runError)
		os.Exit(1)
	}
}
