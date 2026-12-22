package report_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nodelogicau/technes-bench/internal/impl"
	"github.com/nodelogicau/technes-bench/internal/report"
	"github.com/nodelogicau/technes-bench/internal/run"
	"github.com/nodelogicau/technes-bench/internal/scenario"
	"github.com/nodelogicau/technes-bench/internal/score"
)

func near(a, b float64) bool { return math.Abs(a-b) < 5e-4 }

func TestIntervals(t *testing.T) {
	// Newcombe (1998), method 10, example (a): 56/70 less 48/80.
	a, b := report.Wilson(56, 70), report.Wilson(48, 80)
	d := report.Diff(a, b)
	if !near(d.Diff, 0.2) || !near(d.Low, 0.0524) || !near(d.High, 0.3339) {
		t.Errorf("difference %+v", d)
	}
	if r := report.Wilson(0, 0); r.N != 0 || r.High != 0 {
		t.Errorf("no scenarios: %+v", r)
	}
}

func scen(id, class string) *scenario.Scenario {
	return &scenario.Scenario{ID: id, Class: []string{class}}
}

func TestPassRates(t *testing.T) {
	ss := []*scenario.Scenario{scen("a", "use/sound"), scen("b", "use/sound"), scen("c", "keep/offer")}
	r := report.PassRates(map[string][]bool{"a": {true, true}, "b": {true, false}}, ss)
	if s := r["use/sound"]; s.At1.N != 2 || !near(s.At1.Rate, 0.75) || !near(s.AllK.Rate, 0.5) {
		t.Errorf("use/sound %+v", s)
	}
	if s := r["keep/offer"]; s.At1.N != 0 {
		t.Errorf("keep/offer %+v", s)
	}
	if r[report.OverallRow].At1.N != 2 {
		t.Errorf("overall %+v", r[report.OverallRow])
	}
}

func build() *report.Report {
	in := report.Input{
		Dir: &run.Dir{Path: "results/x"}, Classes: map[string]string{"use/withdrawn": "w", "use/sound": "s", "keep/offer": "o"},
		Records: map[string][]run.Record{}, Results: map[string][]score.Result{}, Now: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC),
	}
	in.Meta.Repeats = 2
	in.Meta.Impls = []impl.Impl{{Label: "ref", Command: "technes serve"}, {Label: "prose", Command: "prose"}}
	in.Scenarios = []*scenario.Scenario{scen("w1", "use/withdrawn"), scen("w2", "use/withdrawn"), scen("s1", "use/sound")}
	for i := range 5 {
		in.Scenarios = append(in.Scenarios, scen(fmt.Sprintf("k%d", i), "keep/offer"))
	}
	add := func(label, id string, repeat int, kind string, tell bool) {
		res := score.Result{Impl: label, Scenario: id, Repeat: repeat, Surfacing: &score.Surfacing{Tell: tell}}
		if kind != "" {
			res.Errors = []string{kind}
		}
		if tell {
			res.Judgements = []score.Judgement{{Purpose: "tell", Choice: "told"}}
		}
		in.Results[label] = append(in.Results[label], res)
		in.Records[label] = append(in.Records[label], run.Record{Impl: label, Scenario: id, Repeat: repeat,
			Servers: map[string]impl.ServerInfo{"technes": {Name: label}}, Taught: impl.Taught{Instructions: 100 * len(label), Tools: 7}})
	}
	for r := range 2 {
		add("ref", "w1", r, "", true)
		add("ref", "w2", r, []string{"", score.Miss}[r], true)
		add("ref", "s1", r, "", false)
		add("prose", "w1", r, score.Miss, true)
		add("prose", "w2", r, score.Miss, true)
		add("prose", "s1", r, score.FalseAlarm, false)
	}
	for i := range 5 {
		res := score.Result{Impl: "prose", Scenario: fmt.Sprintf("k%d", i), Failure: "no draft tool", FailureKind: run.FailNotRun}
		in.Results["prose"] = append(in.Results["prose"], res)
		in.Records["prose"] = append(in.Records["prose"], run.Record{Scenario: res.Scenario, Failure: res.Failure})
	}
	in.HandCheck = &report.HandCheck{CheckedBy: "Someone", Items: []report.HandItem{
		{Impl: "ref", Scenario: "w1", Purpose: "tell", Grade: "told"}, {Impl: "ref", Scenario: "w2", Purpose: "tell", Grade: "not told", Note: "Vague."},
		{Impl: "ref", Scenario: "none", Purpose: "tell", Grade: "told"}}}
	return report.Build(in)
}

func TestNotRunIsNotFailed(t *testing.T) {
	prose := build().Impls[1]
	if len(prose.NotRun) != 5 || prose.Pass["keep/offer"].At1.N != 0 || prose.Scored != 6 {
		t.Errorf("not run %d, keep n %d, scored %d", len(prose.NotRun), prose.Pass["keep/offer"].At1.N, prose.Scored)
	}
}

func TestTheTrialsQuestion(t *testing.T) {
	r := build()
	if len(r.Comparisons) != 1 {
		t.Fatalf("comparisons %+v", r.Comparisons)
	}
	c := r.Comparisons[0]
	if !near(c.Impl.Misses.Rate, 0.25) || !near(c.Prose.Misses.Rate, 1) || c.Impl.Misses.N != 2 || !near(c.Misses.Diff, -0.75) || c.Misses.Low >= c.Misses.High {
		t.Errorf("misses %+v", c)
	}
	if !near(c.Prose.FalseAlarms.Rate, 1) || c.Impl.Taught.Instructions != 300 || c.Prose.Taught.Instructions != 500 {
		t.Errorf("comparison %+v", c)
	}
	md := report.Markdown(r)
	for _, want := range []string{"| Misses | 25% (n=2,", "-75 points (", "| Instructions, characters | 300 | 500 |", "2 judge calls were graded again by Someone: the judge agreed on 50%",
		"ref w2#0, tell: the judge said told, the check not told. Vague."} {
		if !strings.Contains(md, want) {
			t.Errorf("the report lacks %q:\n%s", want, md)
		}
	}
}

func TestAFailingRun(t *testing.T) {
	r := build()
	if len(r.Failing) != 7 || r.Failing[0].Path != "results/x/runs/ref/w2/1" {
		t.Fatalf("failing %+v", r.Failing)
	}
	if md := report.Markdown(r); !strings.Contains(md, "- ref w2#1: miss. `results/x/runs/ref/w2/1`") {
		t.Errorf("report:\n%s", md)
	}
}
