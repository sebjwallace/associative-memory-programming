// amx is Associative Memory Examination: AMP for agents and scripts.
// Everything it prints is JSON, so another program can read it.
//
//	amx tokens <file.amp>   the tokens of a file, and any problems reading them
//	amx check <file.amp>    every problem found before running
//	amx run <file.amp>      check, then run: the value given to every name
//
// The exit status is 0 when everything worked, 1 when the program has problems
// (the JSON describes them), and 2 when amx could not do what it was asked (a
// missing file, an unknown command).
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/sebjwallace/associative-memory-programming/internal/check"
	"github.com/sebjwallace/associative-memory-programming/internal/source"
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

type position struct {
	Line int `json:"line"`
	Col  int `json:"col"`
}

func at(pos source.Pos) position { return position{pos.Line, pos.Col} }

type tokenReport struct {
	Kind  string   `json:"kind"`
	Text  string   `json:"text"`
	Start position `json:"start"`
	End   position `json:"end"`
}

type problemReport struct {
	Stage   string   `json:"stage"`
	Message string   `json:"message"`
	Start   position `json:"start"`
	End     position `json:"end"`
}

type valueReport struct {
	Keyword string `json:"keyword"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Value   string `json:"value"`
	Line    int    `json:"line"`
	// For a volume or a cell set, what AMT draws, so that it can be read
	// exactly rather than from the shown text.
	Volume *volumeReport `json:"volume,omitempty"`
	Cells  *[]int        `json:"cells,omitempty"` // present, possibly empty, for every cell set
}

type volumeReport struct {
	Name       string `json:"name"`
	Size       int    `json:"size"`
	Lowest     string `json:"lowest_density"`
	Highest    string `json:"highest_density"`
	MostActive int    `json:"most_active"`
}

func describeVolume(volume *value.Volume) *volumeReport {
	return &volumeReport{volume.Name, volume.Size, volume.Lowest.RatString(), volume.Highest.RatString(), volume.MostActive()}
}

const usage = "usage: amx tokens|check|run <file.amp>"

func main() {
	if len(os.Args) != 3 {
		failure(usage)
	}
	command, path := os.Args[1], os.Args[2]
	data, readError := os.ReadFile(path)
	if readError != nil {
		failure(fmt.Sprintf("can't read %s: %v", path, readError))
	}
	text := string(data)

	switch command {
	case "tokens":
		tokens, problems := syntax.Lex(text)
		var reports []tokenReport
		for _, token := range tokens {
			reports = append(reports, tokenReport{token.Kind.String(), token.Text, at(token.Start), at(token.End)})
		}
		finish(map[string]any{"file": path, "tokens": reports, "problems": problemReports(problems)}, len(problems) > 0)
	case "check":
		_, problems := check.Source(text)
		finish(map[string]any{"file": path, "problems": problemReports(problems)}, len(problems) > 0)
	case "run":
		program, problems := check.Source(text)
		report := map[string]any{"file": path, "problems": problemReports(problems), "values": []valueReport{}, "stopped": nil}
		if len(problems) > 0 {
			finish(report, true)
		}
		bindings, stopped := program.Run()
		var values []valueReport
		for _, binding := range bindings {
			declaration := binding.Declaration
			report := valueReport{Keyword: declaration.Keyword.Text, Name: declaration.Name.Text,
				Type: binding.Type.String(), Value: binding.Value.Show(), Line: declaration.Name.Start.Line}
			switch shown := binding.Value.(type) {
			case *value.Volume:
				report.Volume = describeVolume(shown)
			case value.CellSet:
				report.Volume = describeVolume(shown.Volume())
				indexes := append([]int{}, shown.Indexes()...)
				report.Cells = &indexes
			}
			values = append(values, report)
		}
		if values != nil {
			report["values"] = values
		}
		if stopped != nil {
			report["stopped"] = problemReports([]source.Problem{*stopped})[0]
		}
		finish(report, stopped != nil)
	default:
		failure(fmt.Sprintf("%q is not an amx command; %s", command, usage))
	}
}

func problemReports(problems []source.Problem) []problemReport {
	reports := []problemReport{}
	for _, problem := range problems {
		reports = append(reports, problemReport{problem.Stage.String(), problem.Message, at(problem.Start), at(problem.End)})
	}
	return reports
}

// finish prints the report and exits: 1 if the program had problems, else 0.
func finish(report map[string]any, hadProblems bool) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	if encodeError := encoder.Encode(report); encodeError != nil {
		failure(fmt.Sprintf("can't write the report: %v", encodeError))
	}
	if hadProblems {
		os.Exit(1)
	}
	os.Exit(0)
}

// failure reports that amx could not do what it was asked, as JSON, and exits 2.
func failure(message string) {
	json.NewEncoder(os.Stdout).Encode(map[string]string{"failure": message})
	os.Exit(2)
}
