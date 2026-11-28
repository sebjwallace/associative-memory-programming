// amx is Associative Memory Examination: AMP for agents and scripts.
// Everything it prints is JSON, so another program can read it.
//
//	amx tokens <file.amp>   the tokens of a file, and any problems reading them
//	amx check <file.amp>    every problem found before running
//	amx run <file.amp>      check, then run: the value given to every name
//	amx trace <file.amp>    check, then run, recording every point of the run:
//	                        what AMT's debugger steps through
//	amx test <file.amp>     check, then run the program with its tests: how
//	                        each went, and what was found where one failed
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
	"github.com/sebjwallace/associative-memory-programming/internal/eval"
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
	Keyword string `json:"keyword,omitempty"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Value   string `json:"value"`
	Line    int    `json:"line,omitempty"`
	// For a volume or a cell set, what AMT draws, so that it can be read
	// exactly rather than from the shown text.
	Volume *volumeReport `json:"volume,omitempty"`
	Space  *spaceReport  `json:"space,omitempty"`
	Cells  *[]int        `json:"cells,omitempty"`  // present, possibly empty, for every cell set
	Points []heldReport  `json:"points,omitempty"` // for a cell set of a space: the points it holds values at
	// For an encoding, or a list of them: each one's label, indexes and source.
	Encodings []encodingReport `json:"encodings,omitempty"`
	Assembly  *assemblyReport  `json:"assembly,omitempty"`
	Result    *resultReport    `json:"result,omitempty"`
	Step      *stepReport      `json:"step,omitempty"`
	Heat      *heatReport      `json:"heat,omitempty"`
}

type volumeReport struct {
	Name       string `json:"name"`
	Size       int    `json:"size"`
	Lowest     string `json:"lowest_density"`
	Highest    string `json:"highest_density"`
	MostActive int    `json:"most_active"`
	// Its structure as of this point: every assembly written so far, in order.
	// Given with the volume itself, not with each of its cell sets.
	Version   *int              `json:"version,omitempty"`
	Structure *[]assemblyReport `json:"structure,omitempty"`
}

// resultReport is what asking a volume gave: what completed (or, for touch,
// was reached), each group of rivals held in a tie, the heat, the cue and the
// version of the structure that answered.
type resultReport struct {
	Asked     string              `json:"asked"`
	Completed []candidateReport   `json:"completed"`
	Ties      [][]candidateReport `json:"ties"`
	Settled   bool                `json:"settled"`
	Heat      heatReport          `json:"heat"`
	Cue       []int               `json:"cue"`
	Version   int                 `json:"version"`
}

// stepReport is one step of a completion, as a trace records it: the contest
// over the cue cells still open, every rival's support, what settled, what
// tied, and where the completion stood afterwards.
type stepReport struct {
	Number      int                 `json:"number"`
	Of          int                 `json:"of"`
	Open        []int               `json:"open"`
	Rivals      []candidateReport   `json:"rivals"`
	Settled     []candidateReport   `json:"settled"`
	Ties        [][]candidateReport `json:"ties"`
	Unexplained []int               `json:"unexplained"`
	Found       []int               `json:"found"`
	Contested   []int               `json:"contested"`
	StillOpen   []int               `json:"still_open"`
}

func describeStep(step value.Step) *stepReport {
	candidates := func(found []value.Candidate) []candidateReport {
		reports := []candidateReport{}
		for _, candidate := range found {
			reports = append(reports, candidateReport{candidate.Assembly.Number, candidate.Assembly.Name, candidate.Given,
				candidate.Recalled, candidate.Support})
		}
		return reports
	}
	report := &stepReport{Number: step.Number, Of: step.Of, Open: append([]int{}, step.Open.Indexes()...),
		Rivals: candidates(step.Rivals), Settled: candidates(step.Won), Ties: [][]candidateReport{},
		Unexplained: append([]int{}, step.Unexplained.Indexes()...), Found: append([]int{}, step.Found.Indexes()...),
		Contested: append([]int{}, step.Contested.Indexes()...), StillOpen: append([]int{}, step.Left.Indexes()...)}
	for _, tie := range step.Ties {
		report.Ties = append(report.Ties, candidates(tie))
	}
	return report
}

type candidateReport struct {
	Assembly int    `json:"assembly"` // its number in the volume's structure
	Name     string `json:"name,omitempty"`
	Given    int    `json:"given"`
	Recalled int    `json:"recalled"`
	Support  int    `json:"support"` // cue cells it accounted for in its contest
}

type heatReport struct {
	Unexplained []int `json:"unexplained"`
	Contested   []int `json:"contested"`
	Total       int   `json:"total"`
}

func describeHeat(heat value.Heat) heatReport {
	return heatReport{append([]int{}, heat.Unexplained.Indexes()...), append([]int{}, heat.Contested.Indexes()...), heat.Total()}
}

func describeResult(result value.Result) *resultReport {
	candidate := func(found value.Candidate) candidateReport {
		return candidateReport{found.Assembly.Number, found.Assembly.Name, found.Given, found.Recalled, found.Support}
	}
	report := &resultReport{Asked: result.Asked, Completed: []candidateReport{}, Ties: [][]candidateReport{},
		Settled: result.Settled(), Heat: describeHeat(result.Heat), Cue: append([]int{}, result.Cue.Indexes()...),
		Version: result.Version}
	for _, found := range result.Completed {
		report.Completed = append(report.Completed, candidate(found))
	}
	for _, group := range result.Ties {
		var tie []candidateReport
		for _, found := range group {
			tie = append(tie, candidate(found))
		}
		report.Ties = append(report.Ties, tie)
	}
	return report
}

type assemblyReport struct {
	Number int          `json:"number"`
	Cells  []int        `json:"cells"`
	Fixed  bool         `json:"fixed"`
	Source sourceReport `json:"source"`
}

// describeVolume describes a volume, with its structure as it was at a
// version when version is 0 or more.
func describeVolume(volume *value.Volume, version int) *volumeReport {
	report := &volumeReport{Name: volume.Name, Size: volume.Size, Lowest: volume.Lowest.RatString(),
		Highest: volume.Highest.RatString(), MostActive: volume.MostActive()}
	if version < 0 {
		return report
	}
	structure := []assemblyReport{}
	for _, assembly := range volume.Structure(version) {
		structure = append(structure, describeAssembly(assembly))
	}
	report.Version, report.Structure = &version, &structure
	return report
}

func describeAssembly(assembly *value.Assembly) assemblyReport {
	return assemblyReport{assembly.Number, append([]int{}, assembly.Cells.Indexes()...), assembly.Fixed, describeSource(assembly.Source)}
}

func describeSource(source value.Source) sourceReport {
	return sourceReport{Line: source.Line, Col: source.Col, Split: source.Split, Step: source.Step, Written: source.Written,
		Function: source.Function, CallLine: source.CallLine}
}

// spaceReport describes a space: its cells run point by point, and points run
// along the first dimension fastest.
type spaceReport struct {
	Name     string   `json:"name"`
	Shape    []int    `json:"shape"`
	Capacity int      `json:"capacity"`
	Palette  []string `json:"palette,omitempty"`
	Lowest   int      `json:"lowest_density"`
	Highest  int      `json:"highest_density"`
	Size     int      `json:"size"`
}

type encodingReport struct {
	Label   string       `json:"label"`
	Indexes []int        `json:"indexes"`
	Source  sourceReport `json:"source"`
}

type sourceReport struct {
	Line  int    `json:"line"`
	Col   int    `json:"col"`
	Split string `json:"split,omitempty"` // word or character; empty for a label asked for by name
	Step  int    `json:"step,omitempty"`
	// For an assembly: written by the program, and by which function, if any.
	Written  bool   `json:"written,omitempty"`
	Function string `json:"function,omitempty"`
	CallLine int    `json:"call_line,omitempty"`
}

func describeEncoding(encoding value.Encoding) encodingReport {
	return encodingReport{encoding.Label, encoding.Indexes, describeSource(encoding.Source)}
}

// heldReport is one point of a cell set of a space, and the values it holds:
// palette entries when the space has a palette, positions otherwise.
type heldReport struct {
	At     []int    `json:"at"`
	Values []string `json:"values"`
}

func describeSpace(space *value.Space) *spaceReport {
	report := &spaceReport{Name: space.Name, Shape: space.Shape, Capacity: space.Capacity, Lowest: space.Lowest,
		Highest: space.Highest, Size: space.CellCount()}
	if space.Palette != nil {
		for position := 1; position <= space.Palette.Size(); position++ {
			report.Palette = append(report.Palette, space.Palette.Entry(position))
		}
	}
	return report
}

func describePoints(space *value.Space, cells value.CellSet) []heldReport {
	points := []heldReport{}
	for point := 1; point <= space.Points(); point++ {
		var values []string
		for position := 1; position <= space.Capacity; position++ {
			if !cells.Has(space.Cell(point, position)) {
				continue
			}
			if space.Palette != nil {
				values = append(values, space.Palette.Entry(position))
			} else {
				values = append(values, fmt.Sprint(position))
			}
		}
		if values != nil {
			points = append(points, heldReport{At: space.Coordinates(point), Values: values})
		}
	}
	return points
}

const usage = "usage: amx tokens|check|run|trace|test <file.amp>"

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
			describeDrawable(&report, binding.Value, -1)
			values = append(values, report)
		}
		if values != nil {
			report["values"] = values
		}
		if stopped != nil {
			report["stopped"] = problemReports([]source.Problem{*stopped})[0]
		}
		finish(report, stopped != nil)
	case "test":
		program, problems := check.Source(text)
		report := map[string]any{"file": path, "problems": problemReports(problems), "tests": []testReport{}}
		if len(problems) > 0 {
			finish(report, true)
		}
		_, stopped, outcomes := program.Test()
		tests := []testReport{}
		passed := 0
		for _, outcome := range outcomes {
			if outcome.Passed() {
				passed++
			}
			tests = append(tests, describeOutcome(outcome, text))
		}
		report["tests"], report["passed"], report["failed"] = tests, passed, len(outcomes)-passed
		if stopped != nil {
			report["stopped"] = problemReports([]source.Problem{*stopped})[0]
		}
		finish(report, passed < len(outcomes))
	case "trace":
		program, problems := check.Source(text)
		report := map[string]any{"file": path, "problems": problemReports(problems), "points": []pointReport{}}
		if len(problems) > 0 {
			finish(report, true)
		}
		trace := program.Trace()
		var points []pointReport
		for _, point := range trace.Points {
			points = append(points, describePoint(point))
		}
		report["points"] = points
		finish(report, trace.Points[len(trace.Points)-1].Kind == eval.Stopped)
	default:
		failure(fmt.Sprintf("%q is not an amx command; %s", command, usage))
	}
}

type pointReport struct {
	Kind    string         `json:"kind"`
	Line    int            `json:"line"`
	Depth   int            `json:"depth"`
	Name    string         `json:"name,omitempty"`
	Result  *valueReport   `json:"result,omitempty"`
	Problem *problemReport `json:"problem,omitempty"`
	Frames  []frameReport  `json:"frames"`
}

type frameReport struct {
	Function string        `json:"function"` // empty for the top of the file
	CallLine int           `json:"call_line,omitempty"`
	Values   []valueReport `json:"values"`
}

func describeShown(shown eval.Shown) valueReport {
	report := valueReport{Name: shown.Name, Type: shown.Type, Value: shown.Text, Keyword: "let"}
	if shown.IsConst {
		report.Keyword = "const"
	}
	describeDrawable(&report, shown.Value, shown.Version)
	return report
}

// describeDrawable adds what AMT would draw for a value. A volume is described
// with its structure at version, or as it is now when version is -1.
func describeDrawable(report *valueReport, shown value.Value, version int) {
	versionOf := func(volume *value.Volume) int {
		if version < 0 {
			return volume.Version()
		}
		return version
	}
	switch shown := shown.(type) {
	case value.Encoding:
		report.Encodings = []encodingReport{describeEncoding(shown)}
	case value.List:
		report.Encodings = []encodingReport{}
		for _, item := range shown.Items {
			if encoding, isEncoding := item.(value.Encoding); isEncoding {
				report.Encodings = append(report.Encodings, describeEncoding(encoding))
			}
		}
	case *value.Volume:
		report.Volume = describeVolume(shown, versionOf(shown))
	case *value.Assembly:
		assembly := describeAssembly(shown)
		report.Assembly = &assembly
	case value.Result:
		report.Result = describeResult(shown)
	case value.Step:
		report.Step = describeStep(shown)
	case value.Heat:
		heat := describeHeat(shown)
		report.Heat = &heat
	case *value.Space:
		report.Space = describeSpace(shown)
	case value.CellSet:
		switch holder := shown.Holder().(type) {
		case *value.Volume:
			report.Volume = describeVolume(holder, -1)
		case *value.Space:
			report.Space = describeSpace(holder)
			report.Points = describePoints(holder, shown)
		}
		indexes := append([]int{}, shown.Indexes()...)
		report.Cells = &indexes
	}
}

func describePoint(point eval.Point) pointReport {
	report := pointReport{Kind: point.Kind.String(), Line: point.Line, Depth: point.Depth(), Name: point.Name, Frames: []frameReport{}}
	if point.Result != nil {
		result := describeShown(*point.Result)
		result.Keyword = ""
		report.Result = &result
	}
	if point.Problem != nil {
		problem := problemReports([]source.Problem{*point.Problem})[0]
		report.Problem = &problem
	}
	for _, frame := range point.Frames {
		described := frameReport{Function: frame.Function, CallLine: frame.CallLine, Values: []valueReport{}}
		for _, shown := range frame.Values {
			value := describeShown(shown)
			if frame.Function != "" {
				value.Keyword = "" // a function's frame holds parameters and lets alike
			}
			described.Values = append(described.Values, value)
		}
		report.Frames = append(report.Frames, described)
	}
	return report
}

// testReport is how one test went: passed, failed (with each expect that
// didn't hold, as written, and what was found), stopped, or not run.
type testReport struct {
	Name     string          `json:"name"`
	Line     int             `json:"line"`
	Outcome  string          `json:"outcome"`
	Failures []failureReport `json:"failures,omitempty"`
	Problem  *problemReport  `json:"problem,omitempty"`
	NotRun   string          `json:"not_run,omitempty"`
}

type failureReport struct {
	Expect string   `json:"expect"` // as written
	Detail string   `json:"detail"` // what was found
	Start  position `json:"start"`
}

func describeOutcome(outcome eval.TestOutcome, text string) testReport {
	report := testReport{Name: outcome.Test.Title(), Line: outcome.Test.Start().Line, Outcome: "passed", NotRun: outcome.NotRun}
	for _, failure := range outcome.Failures {
		report.Outcome = "failed"
		report.Failures = append(report.Failures, failureReport{
			Expect: text[failure.Expect.Start().Offset:failure.Expect.End().Offset], Detail: failure.Detail,
			Start: at(failure.Expect.Start()),
		})
	}
	if outcome.Problem != nil {
		report.Outcome = "stopped"
		problem := problemReports([]source.Problem{*outcome.Problem})[0]
		report.Problem = &problem
	}
	if outcome.NotRun != "" {
		report.Outcome = "not_run"
	}
	return report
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
