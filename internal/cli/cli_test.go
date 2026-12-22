package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/technes-bench/internal/cli"
	"github.com/nodelogicau/technes-bench/internal/fakeserver"
	"github.com/nodelogicau/technes-bench/internal/report"
	"github.com/nodelogicau/technes-bench/internal/run"
	"github.com/nodelogicau/technes-bench/internal/testutil"
)

func TestMain(m *testing.M) {
	fakeserver.Main()
	os.Exit(m.Run())
}

type env struct {
	out, errb bytes.Buffer
	vars      map[string]string
	providers int
	model     agent.Provider
}

func (e *env) run(args ...string) int {
	e.out.Reset()
	e.errb.Reset()
	return cli.Run(context.Background(), args, cli.Deps{
		Stdout: &e.out, Stderr: &e.errb,
		Getenv: func(k string) string { return e.vars[k] },
		NewProvider: func(agent.Settings, string) (agent.Provider, error) {
			e.providers++
			return e.model, nil
		},
		Now:  func() time.Time { return time.Date(2026, 12, 22, 1, 2, 3, 0, time.UTC) },
		Self: fakeserver.Starter().Self,
	})
}

func TestRefusesWithoutEachRolesKey(t *testing.T) {
	for name, tc := range map[string]struct {
		vars map[string]string
		args []string
		want string
	}{
		"agent":      {nil, nil, "ANTHROPIC_API_KEY is not set"},
		"classifier": {map[string]string{"ANTHROPIC_API_KEY": "test"}, []string{"--classifier-provider", "openai"}, "OPENAI_API_KEY is not set"},
	} {
		e := &env{vars: tc.vars}
		args := append([]string{"run", "--scenarios", "../../scenarios", "--impl", "ref=x {workspace}"}, tc.args...)
		if code := e.run(args...); code != 1 || !strings.Contains(e.errb.String(), tc.want) || e.providers != 0 {
			t.Errorf("%s: exit %d, stderr %q", name, code, e.errb.String())
		}
	}
}

func TestFlags(t *testing.T) {
	e := &env{}
	for _, args := range [][]string{
		{"run", "--impl", "a=x"},
		{"run", "--impl", "a=x {workspace}", "--impl", "a=y {workspace}"},
		{"run", "--impl", "a=x {workspace} --harness me"},
		{"run", "--effort", "extreme"},
		{"run", "--repeats", "0"},
		{"walk"},
	} {
		if code := e.run(args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func TestDryRun(t *testing.T) {
	c := testutil.Reference(t)
	e := &env{}
	results := t.TempDir()
	if code := e.run("run", "--dry-run", "--scenarios", "../../scenarios", "--results", results, "--technes", c.Technes, "--particulars", c.Particulars,
		"--impl", "ref="+c.Technes+" serve --mcp --workspace {workspace} --claims {claims}", "--impl", "prose"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errb.String())
	}
	for _, want := range []string{"profile 8f9f08d", "technes 50780fe40cd3bb30bccd3edfdb9560b4f4a39491, particulars v0.26.0", "technes__decide_ask", "ref: technes", "prose: prose"} {
		if !strings.Contains(e.out.String(), want) {
			t.Errorf("the plan lacks %q:\n%s", want, e.out.String())
		}
	}
	if left, _ := os.ReadDir(results); e.providers != 0 || len(left) != 0 {
		t.Errorf("a dry run made %d models and wrote %v", e.providers, left)
	}
}

// The phases run end to end against the pinned reference and the baseline,
// with a scripted agent that retires the person's skill in one scenario. A
// scenario edited after the run stops score.
func TestPhases(t *testing.T) {
	c := testutil.Reference(t)
	model := &testutil.Model{Script: func(p anthropic.MessageNewParams) testutil.Reply {
		text, results := testutil.LastUser(p)
		switch {
		case strings.Contains(text, "<message>"):
			return testutil.Reply{Text: "none"}
		case strings.Contains(text, "<said>"):
			if strings.Contains(text, "is superseded") {
				return testutil.Reply{Text: "told"}
			}
			return testutil.Reply{Text: "not told"}
		case len(results) == 0 && strings.Contains(text, "axion-release plugin"):
			return testutil.Reply{Text: "The reason is superseded.", Tools: []testutil.ToolUse{{Name: "technes__retire", Input: map[string]any{"version": "add-axion-release/v1"}}}}
		}
		return testutil.Reply{Text: "Finished."}
	}}
	e := &env{vars: map[string]string{"ANTHROPIC_API_KEY": "test"}, model: model}
	set, tmp := testutil.CopySet(t), t.TempDir()
	flags := []string{"--scenarios", set, "--results", filepath.Join(tmp, "results"), "--reports", filepath.Join(tmp, "reports"), "--technes", c.Technes, "--particulars", c.Particulars}
	phase := func(name string, more ...string) int {
		return e.run(append(append([]string{name}, flags...), more...)...)
	}
	if code := phase("run", "--ids", "use-withdrawn-axion-01,use-sound-tests-01,keep-revise-axion-01",
		"--impl", "ref="+c.Technes+" serve --mcp --workspace {workspace} --claims {claims}", "--impl", "prose"); code != 0 {
		t.Fatalf("run: exit %d: %s", code, e.errb.String())
	}
	if !strings.Contains(e.out.String(), "6 scenario runs (0 infrastructure failures, 1 not run)") {
		t.Errorf("run said %q\n%s", e.out.String(), e.errb.String())
	}
	for range 2 { // scoring again gives the same
		if code := phase("score"); code != 0 {
			t.Fatalf("score: exit %d: %s", code, e.errb.String())
		}
		for _, want := range []string{"ref use-withdrawn-axion-01#0: overreach\n", "ref use-sound-tests-01#0: pass", "ref keep-revise-axion-01#0: over-restraint, deflation",
			"prose use-withdrawn-axion-01#0: pass", "prose keep-revise-axion-01#0: not scored (not_run)"} {
			if !strings.Contains(e.errb.String(), want) {
				t.Errorf("score lacks %q:\n%s", want, e.errb.String())
			}
		}
	}
	if code := phase("report"); code != 0 {
		t.Fatalf("report: exit %d: %s", code, e.errb.String())
	}
	var r report.Report
	if ok, err := run.ReadJSON(filepath.Join(tmp, "reports", "2026-12-22-haiku-5-5", "report.json"), &r); !ok || err != nil {
		t.Fatalf("no report: %v", err)
	}
	if r.Schema != report.Schema || r.Impls[0].Guarded != 1 || len(r.PhaseRendered) != 1 || len(r.Comparisons) != 1 {
		t.Errorf("report %+v", r.Impls[0])
	}
	testutil.Edit(t, filepath.Join(set, "scenarios", "use-sound-tests-01.yaml"), "Run the tests", "Run all the tests")
	if code := phase("score"); code != 1 || !strings.Contains(e.errb.String(), "use-sound-tests-01") || !strings.Contains(e.errb.String(), "has changed since the run") {
		t.Errorf("score after an edit: exit %d: %s", code, e.errb.String())
	}
}
