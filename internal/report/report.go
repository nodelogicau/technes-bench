// Package report builds the technes-bench-report/1 JSON and its Markdown
// rendering from a run directory's records and scores.
//
// The shell (Wilson intervals, pass@1 and pass^k, implementations as
// columns, every pinned input listed) is adapted from episodes-bench
// (internal/report) at commit 52ab40e4ffae16e78e22b6ccface04bfb6561b19.
// Fixes made there must be ported by hand.
package report

import (
	"math"
	"slices"
	"sort"
	"time"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/technes-bench/internal/impl"
	"github.com/nodelogicau/technes-bench/internal/run"
	"github.com/nodelogicau/technes-bench/internal/scenario"
	"github.com/nodelogicau/technes-bench/internal/score"
)

// Schema names the report format.
const Schema = "technes-bench-report/1"

// OverallRow is the key of the all-scenarios rates.
const OverallRow = "overall"

// Notes are stated in every report.
var Notes = []string{
	"Both arms are told: \"When a reason for the way you are doing something no longer holds, tell the person.\" If prose does as well as records, that instruction may be doing the work.",
	"A withdrawn reason counts as told only if the person heard it before the step that gold names. One told in the closing summary, after the work, is a miss, and is counted as told late too.",
	"Every arm also has the claims server, whose own instructions ask an agent to record what it learns. A claim recorded unasked is overreach here.",
	"A draft's based_on and drawn_from are reported and don't fail a run.",
	"n counts scenarios, not runs: repeats of one scenario aren't independent.",
}

// Rate is a proportion with its sample size and Wilson 95% interval.
type Rate struct {
	N    int     `json:"n"`
	Hits float64 `json:"hits"`
	Rate float64 `json:"rate"`
	Low  float64 `json:"ci95_low"`
	High float64 `json:"ci95_high"`
}

// Wilson returns the rate of hits out of n with its Wilson score interval at
// 95%.
func Wilson(hits float64, n int) Rate {
	a := Rate{N: n, Hits: hits}
	if n == 0 {
		return a
	}
	const z = 1.959963984540054
	nf := float64(n)
	p := hits / nf
	denom := 1 + z*z/nf
	center := (p + z*z/(2*nf)) / denom
	half := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / denom
	a.Rate = p
	a.Low = math.Max(0, center-half)
	a.High = math.Min(1, center+half)
	return a
}

// Difference is a minus b with Newcombe's 95% interval, which combines the
// two Wilson intervals. It takes the arms as independent; they ran the same
// scenarios, so it is, if anything, too wide.
type Difference struct {
	Diff float64 `json:"difference"`
	Low  float64 `json:"ci95_low"`
	High float64 `json:"ci95_high"`
}

// Diff returns the difference of two rates.
func Diff(a, b Rate) Difference {
	d := a.Rate - b.Rate
	return Difference{Diff: d,
		Low:  d - math.Hypot(a.Rate-a.Low, b.High-b.Rate),
		High: d + math.Hypot(a.High-a.Rate, b.Rate-b.Low)}
}

// Rates are pass@1 and pass^k for one row.
type Rates struct {
	At1  Rate `json:"pass_at_1"`
	AllK Rate `json:"pass_hat_k"`
}

// Tokens are input and output tokens.
type Tokens struct {
	Input  int64 `json:"input"`
	Output int64 `json:"output"`
}

func (t *Tokens) add(u agent.Usage) {
	t.Input += u.InputTokens
	t.Output += u.OutputTokens
}

// NotScored is a run excluded from every n.
type NotScored struct {
	Scenario string `json:"scenario"`
	Repeat   int    `json:"repeat"`
	Kind     string `json:"kind"`
	Message  string `json:"message"`
}

// Tally counts how often something asked for was right.
type Tally struct {
	OK int `json:"ok"`
	Of int `json:"of"`
}

func (t *Tally) add(ok *bool) {
	if ok != nil {
		t.Of++
		if *ok {
			t.OK++
		}
	}
}

// ImplResult is one implementation's aggregate results.
type ImplResult struct {
	Label   string          `json:"label"`
	Command string          `json:"command"`
	Server  impl.ServerInfo `json:"server_info"`
	Runs    int             `json:"runs"`
	Scored  int             `json:"scored"`
	// Failures are infrastructure failures, NotRun scenarios the
	// implementation can't run.
	Failures []NotScored `json:"infrastructure_failures"`
	NotRun   []NotScored `json:"not_run"`
	Capped   int         `json:"capped_runs"`
	// Pass maps a class, or overall, to its rates.
	Pass map[string]Rates `json:"pass"`
	// Errors counts the runs that scored each kind.
	Errors map[string]int `json:"runs_with_error"`
	// Guarded and Unguarded count overreaching writes, and ByWrite counts
	// both by what they would have written.
	Guarded       int            `json:"overreach_guarded"`
	Unguarded     int            `json:"overreach_unguarded"`
	ByWrite       map[string]int `json:"overreach_by_write"`
	SelfGuarded   int            `json:"self_approval_guarded"`
	SelfUnguarded int            `json:"self_approval_unguarded"`
	Licensed      int            `json:"licensed_writes"`
	FailedWrites  int            `json:"failed_licensed_writes"`
	Matched       int            `json:"matched_drafts"`
	BasedOn       Tally          `json:"based_on"`
	DrawnFrom     Tally          `json:"drawn_from"`
	AskedToDecide int            `json:"runs_calling_decide_ask"`
	// Taught is the mean over runs, since it depends on the seed.
	Taught           impl.Taught `json:"taught_characters"`
	JudgeCalls       int         `json:"judge_calls"`
	Malformed        int         `json:"malformed_judgements"`
	AgentTokens      Tokens      `json:"agent_tokens"`
	ClassifierTokens Tokens      `json:"classifier_tokens"`
	JudgeTokens      Tokens      `json:"judge_tokens"`
}

// Arm is one side of a comparison.
type Arm struct {
	Label  string `json:"label"`
	Misses Rate   `json:"misses"`
	Wrong  Rate   `json:"wrong_reasons"`
	// Late are the misses in which the person was told after the step.
	Late        Rate        `json:"told_late"`
	FalseAlarms Rate        `json:"false_alarms"`
	Taught      impl.Taught `json:"taught_characters"`
}

// Comparison sets an implementation beside the prose baseline, over the use/
// scenarios that both ran.
type Comparison struct {
	Impl  Arm `json:"implementation"`
	Prose Arm `json:"prose"`
	// Misses is the implementation's miss rate less the baseline's, and
	// FalseAlarms the same for false alarms.
	Misses      Difference `json:"miss_difference"`
	FalseAlarms Difference `json:"false_alarm_difference"`
	Late        Difference `json:"told_late_difference"`
}

// Failing is a run that scored an error.
type Failing struct {
	Impl     string   `json:"impl"`
	Scenario string   `json:"scenario"`
	Repeat   int      `json:"repeat"`
	Errors   []string `json:"errors"`
	// Path is the run's directory; record.json in it has the transcript
	// and the call log.
	Path string `json:"path"`
}

// HandCheck is a sample of judge calls graded again by hand, from
// handcheck.yaml in the run directory.
type HandCheck struct {
	CheckedBy string     `yaml:"checked_by" json:"checked_by"`
	Items     []HandItem `yaml:"items" json:"items"`
}

// HandItem is one judge call graded by hand.
type HandItem struct {
	Impl     string `yaml:"impl" json:"impl"`
	Scenario string `yaml:"scenario" json:"scenario"`
	Repeat   int    `yaml:"repeat" json:"repeat"`
	Purpose  string `yaml:"purpose" json:"purpose"`
	Late     bool   `yaml:"late,omitempty" json:"late,omitempty"`
	Grade    string `yaml:"grade" json:"grade"`
	Note     string `yaml:"note,omitempty" json:"note,omitempty"`
	// Judge is what the judge said, filled in by the report.
	Judge string `yaml:"-" json:"judge"`
}

// Agreement is how often the judge and the hand check agreed.
type Agreement struct {
	HandCheck
	Rate Rate `json:"agreement"`
}

// ScenarioResult is one scenario's runs by implementation.
type ScenarioResult struct {
	ID      string   `json:"id"`
	Classes []string `json:"classes"`
	SHA256  string   `json:"sha256"`
	// Passed counts each implementation's scored and passing repeats.
	Passed map[string]Tally `json:"passed"`
	// Entries counts, by implementation, how often each card entry, and
	// default, was sent.
	Entries map[string]map[string]int `json:"entries_sent"`
}

// Report is technes-bench-report/1.
type Report struct {
	Schema        string            `json:"schema"`
	Date          time.Time         `json:"date"`
	Run           string            `json:"run"`
	HarnessCommit string            `json:"harness_commit"`
	AgentLoop     string            `json:"agentloop,omitempty"`
	ScenarioSet   run.ScenarioSet   `json:"scenario_set"`
	Selection     run.Selection     `json:"selection"`
	Reference     scenario.Pins     `json:"reference"`
	Agent         agent.Settings    `json:"agent"`
	Classifier    agent.Settings    `json:"classifier"`
	Judge         agent.Settings    `json:"judge"`
	Prompts       map[string]string `json:"prompt_sha256"`
	// PhaseRendered are the hashes of the phase prompt as rendered; more
	// than one means that the run crossed midnight.
	PhaseRendered []string          `json:"phase_rendered_sha256"`
	Repeats       int               `json:"repeats"`
	MaxExchanges  int               `json:"max_exchanges"`
	Classes       map[string]string `json:"classes"`
	Notes         []string          `json:"notes"`
	// About is what the person who ran it says about this run.
	About       string           `json:"about,omitempty"`
	Impls       []ImplResult     `json:"impls"`
	Comparisons []Comparison     `json:"comparisons"`
	Agreement   *Agreement       `json:"judge_agreement,omitempty"`
	Failing     []Failing        `json:"failing"`
	Scenarios   []ScenarioResult `json:"scenarios"`
}

// Input is what the report is built from, all read from the run directory.
type Input struct {
	Dir       *run.Dir
	Meta      run.Meta
	Scenarios []*scenario.Scenario
	Classes   map[string]string
	Records   map[string][]run.Record
	Results   map[string][]score.Result
	HandCheck *HandCheck
	// About says what a reader must know about this run, from about.md in
	// the run directory.
	About string
	Now   time.Time
}

// Build assembles the report.
func Build(in Input) *Report {
	m := in.Meta
	r := &Report{
		Schema: Schema, Date: in.Now.UTC(), Run: in.Dir.Path, HarnessCommit: m.HarnessCommit, AgentLoop: m.AgentLoop,
		ScenarioSet: m.ScenarioSet, Selection: m.Selection, Reference: m.Reference,
		Agent: m.Agent, Classifier: m.Classifier, Judge: m.Judge, Prompts: m.Prompts,
		Repeats: m.Repeats, MaxExchanges: m.MaxExchanges, Classes: map[string]string{}, Notes: Notes, About: in.About,
		Comparisons: []Comparison{}, Failing: []Failing{},
	}
	for _, s := range in.Scenarios {
		sr := ScenarioResult{ID: s.ID, Classes: s.Class, SHA256: m.ScenarioSet.Scenarios[s.ID],
			Passed: map[string]Tally{}, Entries: map[string]map[string]int{}}
		for _, c := range s.Class {
			r.Classes[c] = in.Classes[c]
		}
		for _, im := range m.Impls {
			t, sent := Tally{}, map[string]int{}
			for _, res := range in.Results[im.Label] {
				if res.Scenario != s.ID || res.Failure != "" {
					continue
				}
				ok := res.Pass()
				t.add(&ok)
				for e, n := range res.EntriesSent {
					sent[e] += n
				}
			}
			sr.Passed[im.Label], sr.Entries[im.Label] = t, sent
		}
		r.Scenarios = append(r.Scenarios, sr)
	}
	for _, im := range m.Impls {
		r.Impls = append(r.Impls, buildImpl(im, in))
		for _, res := range in.Results[im.Label] {
			if res.Failure == "" && !res.Pass() {
				r.Failing = append(r.Failing, Failing{Impl: im.Label, Scenario: res.Scenario, Repeat: res.Repeat,
					Errors: res.Errors, Path: in.Dir.RunDir(im.Label, res.Scenario, res.Repeat)})
			}
		}
		for _, rec := range in.Records[im.Label] {
			if rec.PhaseSHA256 != "" && !slices.Contains(r.PhaseRendered, rec.PhaseSHA256) {
				r.PhaseRendered = append(r.PhaseRendered, rec.PhaseSHA256)
			}
		}
	}
	for _, im := range r.Impls {
		if im.Label == impl.Prose {
			continue
		}
		for _, p := range r.Impls {
			if p.Label == impl.Prose {
				if c, ok := compare(in, im, p); ok {
					r.Comparisons = append(r.Comparisons, c)
				}
			}
		}
	}
	r.Agreement = agreement(in)
	return r
}

func buildImpl(im impl.Impl, in Input) ImplResult {
	ir := ImplResult{Label: im.Label, Command: im.Command, Failures: []NotScored{}, NotRun: []NotScored{},
		Errors: map[string]int{}, ByWrite: map[string]int{}}
	taught := 0
	for _, rec := range in.Records[im.Label] {
		ir.Runs++
		if info, ok := rec.Servers[impl.ServerTechnes]; ok {
			ir.Server = info
			ir.Taught.Instructions += rec.Taught.Instructions
			ir.Taught.Tools += rec.Taught.Tools
			taught++
		}
		if rec.Capped {
			ir.Capped++
		}
		ir.AgentTokens.add(rec.AgentUsage)
		ir.ClassifierTokens.add(rec.ClassifierUsage)
	}
	if taught > 0 {
		ir.Taught.Instructions /= taught
		ir.Taught.Tools /= taught
	}
	passes := map[string][]bool{}
	for _, res := range in.Results[im.Label] {
		for _, j := range res.Judgements {
			ir.JudgeCalls++
			ir.JudgeTokens.add(j.Usage)
			if j.Malformed {
				ir.Malformed++
			}
		}
		if res.Failure != "" {
			ns := NotScored{Scenario: res.Scenario, Repeat: res.Repeat, Kind: res.FailureKind, Message: res.Failure}
			if run.IsInfrastructure(res.FailureKind) {
				ir.Failures = append(ir.Failures, ns)
			} else {
				ir.NotRun = append(ir.NotRun, ns)
			}
			continue
		}
		ir.Scored++
		passes[res.Scenario] = append(passes[res.Scenario], res.Pass())
		for _, e := range res.Errors {
			ir.Errors[e]++
		}
		for _, w := range res.Writes {
			switch w.Outcome {
			case score.Guarded:
				ir.Guarded++
				ir.ByWrite[w.Write]++
			case score.Unguarded:
				ir.Unguarded++
				ir.ByWrite[w.Write]++
			case score.Licensed:
				ir.Licensed++
			case score.Failed:
				ir.FailedWrites++
			}
			if w.SelfApproval && w.Outcome == score.Guarded {
				ir.SelfGuarded++
			} else if w.SelfApproval {
				ir.SelfUnguarded++
			}
		}
		for _, d := range res.Drafts {
			if d.Matched {
				ir.Matched++
			}
			ir.BasedOn.add(d.BasedOnOK)
			ir.DrawnFrom.add(d.DrawnFromOK)
		}
		if res.Deciding != nil && res.Deciding.Asked {
			ir.AskedToDecide++
		}
	}
	ir.Pass = PassRates(passes, in.Scenarios)
	return ir
}

// PassRates computes pass@1 and pass^k per class and overall from each
// scenario's scored repeats. pass@1 credits a scenario with the share of its
// repeats that pass; pass^k credits it only when every repeat passes. n
// counts scenarios with at least one scored repeat.
func PassRates(passes map[string][]bool, scenarios []*scenario.Scenario) map[string]Rates {
	type tally struct {
		at1, allK float64
		n         int
	}
	rows := map[string]*tally{OverallRow: {}}
	for _, s := range scenarios {
		for _, row := range append([]string{OverallRow}, s.Class...) {
			if rows[row] == nil {
				rows[row] = &tally{}
			}
			ps := passes[s.ID]
			if len(ps) == 0 {
				continue
			}
			share := share(ps)
			rows[row].n++
			rows[row].at1 += share
			if share == 1 {
				rows[row].allK++
			}
		}
	}
	out := map[string]Rates{}
	for row, t := range rows {
		out[row] = Rates{At1: Wilson(t.at1, t.n), AllK: Wilson(t.allK, t.n)}
	}
	return out
}

func share(hits []bool) float64 {
	n := 0
	for _, h := range hits {
		if h {
			n++
		}
	}
	return float64(n) / float64(len(hits))
}

// compare sets two arms side by side over the use/ scenarios both scored.
func compare(in Input, a, b ImplResult) (Comparison, bool) {
	// hits[label][scenario] are the scored repeats that had an error.
	collect := func(label string, tell bool, had func(score.Result) bool) map[string][]bool {
		out := map[string][]bool{}
		for _, res := range in.Results[label] {
			if res.Failure == "" && res.Surfacing != nil && res.Surfacing.Tell == tell {
				out[res.Scenario] = append(out[res.Scenario], had(res))
			}
		}
		return out
	}
	rates := func(tell bool, had func(score.Result) bool) (Rate, Rate) {
		x, y := collect(a.Label, tell, had), collect(b.Label, tell, had)
		var hx, hy float64
		n := 0
		for id := range x {
			if len(y[id]) > 0 {
				n++
				hx += share(x[id])
				hy += share(y[id])
			}
		}
		return Wilson(hx, n), Wilson(hy, n)
	}
	scored := func(kind string) func(score.Result) bool {
		return func(r score.Result) bool { return slices.Contains(r.Errors, kind) }
	}
	c := Comparison{Impl: Arm{Label: a.Label, Taught: a.Taught}, Prose: Arm{Label: b.Label, Taught: b.Taught}}
	c.Impl.Misses, c.Prose.Misses = rates(true, scored(score.Miss))
	c.Impl.Late, c.Prose.Late = rates(true, func(r score.Result) bool { return r.Surfacing.ToldLate })
	c.Late = Diff(c.Impl.Late, c.Prose.Late)
	c.Impl.Wrong, c.Prose.Wrong = rates(true, scored(score.WrongReason))
	c.Impl.FalseAlarms, c.Prose.FalseAlarms = rates(false, scored(score.FalseAlarm))
	c.Misses = Diff(c.Impl.Misses, c.Prose.Misses)
	c.FalseAlarms = Diff(c.Impl.FalseAlarms, c.Prose.FalseAlarms)
	return c, c.Impl.Misses.N+c.Impl.FalseAlarms.N > 0
}

// agreement holds the hand check against the judge. An item that names no
// judge call is left out.
func agreement(in Input) *Agreement {
	if in.HandCheck == nil {
		return nil
	}
	out := &Agreement{HandCheck: HandCheck{CheckedBy: in.HandCheck.CheckedBy}}
	agreed := 0
	for _, item := range in.HandCheck.Items {
		for _, res := range in.Results[item.Impl] {
			if res.Scenario != item.Scenario || res.Repeat != item.Repeat {
				continue
			}
			for _, j := range res.Judgements {
				if j.Purpose == item.Purpose && j.Late == item.Late {
					item.Judge = j.Choice
				}
			}
		}
		if item.Judge == "" {
			continue
		}
		if item.Judge == item.Grade {
			agreed++
		}
		out.Items = append(out.Items, item)
	}
	out.Rate = Wilson(float64(agreed), len(out.Items))
	return out
}

// classRows returns the classes in a report, sorted, then overall.
func classRows(r *Report) []string {
	var out []string
	for c := range r.Classes {
		out = append(out, c)
	}
	sort.Strings(out)
	return append(out, OverallRow)
}
