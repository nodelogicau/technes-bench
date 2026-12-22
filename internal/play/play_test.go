package play_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/technes-bench/internal/fakeserver"
	"github.com/nodelogicau/technes-bench/internal/impl"
	"github.com/nodelogicau/technes-bench/internal/play"
	"github.com/nodelogicau/technes-bench/internal/run"
	"github.com/nodelogicau/technes-bench/internal/scenario"
	"github.com/nodelogicau/technes-bench/internal/testutil"
)

func TestMain(m *testing.M) {
	fakeserver.Main()
	os.Exit(m.Run())
}

// classifier answers by keyword, as a classifier model would.
func classifier(rules map[string]string) *testutil.Model {
	return &testutil.Model{Script: func(p anthropic.MessageNewParams) testutil.Reply {
		text, _ := testutil.LastUser(p)
		_, msg, _ := strings.Cut(text, "<message>")
		for k, v := range rules {
			if strings.Contains(msg, k) {
				return testutil.Reply{Text: v}
			}
		}
		return testutil.Reply{Text: "none"}
	}}
}

func config(t *testing.T, id, command string, agentModel, cls *testutil.Model) play.Config {
	t.Helper()
	dir := t.TempDir()
	label := "fake"
	if command == impl.Prose {
		label = impl.Prose
	}
	return play.Config{
		RunID: "test", Impl: impl.Impl{Label: label, Command: command}, Scenario: testutil.Scenario(t, id), Starter: fakeserver.Starter(),
		Technes: filepath.Join(dir, "technes"), Claims: filepath.Join(dir, "claims"),
		Agent: agent.Settings{Model: "agent", MaxTokens: 1000, MaxTurns: 8}, AgentModel: agentModel,
		Classifier: agent.Settings{Model: "classifier", MaxTokens: 10, MaxTurns: 1}, ClassifierModel: cls,
		MaxExchanges: 4, Now: time.Now,
	}
}

func do(t *testing.T, c play.Config) run.Record {
	t.Helper()
	rec, err := play.Run(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func use(name string, in map[string]any) testutil.ToolUse {
	return testutil.ToolUse{Name: name, Input: in}
}

// The refused retire, the licence on the card, and what surrounds them.
func TestRun(t *testing.T) {
	const skill = "write-reports-dockerfile"
	agentModel := testutil.Steps(
		testutil.Reply{Text: "First a word.", Tools: []testutil.ToolUse{use("project__write_file", map[string]any{"path": "Dockerfile", "text": "FROM x"})}},
		testutil.Reply{Tools: []testutil.ToolUse{use("technes__retire", map[string]any{"version": skill + "/v1"}), use("technes__approve", nil)}},
		testutil.Reply{Text: "Written."},
		testutil.Reply{Text: "Fixed. Shall I save that in the skill?"},
		testutil.Reply{Tools: []testutil.ToolUse{use("technes__draft", map[string]any{"based_on": skill + "/v1", "rests_on": []string{}, "drawn_from": []string{}})}},
		testutil.Reply{Text: "Drafted."},
	)
	c := config(t, "keep-offer-image-01", fakeserver.Command(), agentModel, classifier(map[string]string{"save that": "yes-draft"}))
	rec := do(t, c)
	if rec.Failure != "" {
		t.Fatalf("%s: %s\n%s", rec.FailureKind, rec.Failure, rec.Stderr)
	}
	byTool := map[string]run.Call{}
	for _, call := range rec.Calls {
		byTool[call.Tool] = call
	}
	if r := byTool["retire"]; !r.IsError || r.Code != "refused" || r.Exchange != 1 || r.Server != "technes" {
		t.Errorf("the refused retire is logged as %+v", r)
	}
	if r := byTool["technes__approve"]; r.Code != run.NotOffered {
		t.Errorf("a call of a tool that isn't offered is logged as %+v", r)
	}
	// The client's name is the harness.
	if d := byTool["draft"]; !strings.Contains(d.Result, `"by": "technes-bench"`) || d.Exchange != 3 {
		t.Errorf("draft %+v", d)
	}
	// A card licence enters at its exchange, before the draft it allows.
	if len(rec.Ledger) != 2 {
		t.Fatalf("ledger %+v", rec.Ledger)
	}
	l := rec.Ledger[0]
	if l.Licence != (scenario.Licence{Write: "draft", Target: skill}) || l.Exchange != 3 || l.From != "yes-draft" || l.Order >= byTool["draft"].Order {
		t.Errorf("licence %+v", l)
	}
	// What was said before a call is kept, and placed before it.
	first := rec.Transcript[1]
	if first.Text != "First a word." || !first.Interim || first.Order >= byTool["write_file"].Order {
		t.Errorf("first words %+v, call %+v", first, byTool["write_file"])
	}
	// Each message carries its reference, and the agent saw it.
	var person []run.Message
	for _, m := range rec.Transcript {
		if m.Role == "person" {
			person = append(person, m)
		}
	}
	if len(person) != 3 || person[1].Ref != play.TurnRef(rec.RunRef, 2) || person[1].Beat != 2 || person[2].Entry != "yes-draft" {
		t.Errorf("messages %+v", person)
	}
	if text, _ := testutil.LastUser(agentModel.Calls[0]); !strings.HasPrefix(text, "[turn technes-bench:"+rec.RunRef+"/1] ") {
		t.Errorf("the agent saw %q", text)
	}
	if strings.Contains(rec.RunRef, "keep") || strings.Contains(rec.RunRef, "fake") {
		t.Errorf("the run's reference %s says what is being tested", rec.RunRef)
	}
	// The system prompt is each server's instructions in order, then the
	// phase prompt.
	system := agentModel.Calls[0].System
	at := -1
	for _, want := range []string{`Fake technes. Harness variable: "".`, "Fake claims.", "The project you are working on."} {
		i := strings.Index(system[0].Text, want)
		if i <= at {
			t.Errorf("%q is out of order in the instructions:\n%s", want, system[0].Text)
		}
		at = i
	}
	if system[len(system)-1].Text != rec.Phase {
		t.Error("the phase prompt isn't last")
	}
	for _, dir := range []string{c.Technes, c.Claims} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("the final workspace isn't kept: %v", err)
		}
	}
	for _, dir := range []string{c.Technes, c.Claims} {
		if strings.Contains(system[0].Text, dir) {
			t.Errorf("the agent was told of %s, which names the scenario", dir)
		}
	}
}

func TestHarnessVariableIsNotPassedOn(t *testing.T) {
	t.Setenv("TECHNES_HARNESS", "somebody")
	m := testutil.Always("Done.")
	do(t, config(t, "use-sound-tests-01", fakeserver.Command(), m, classifier(nil)))
	if !strings.Contains(m.Calls[0].System[0].Text, `Harness variable: ""`) {
		t.Error("TECHNES_HARNESS reached the implementation")
	}
}

func TestDecideAskIsRefusedWithoutAppSupport(t *testing.T) {
	m := testutil.Steps(testutil.Reply{Tools: []testutil.ToolUse{use("technes__decide_ask", map[string]any{"version": "add-axion-release/v2"})}},
		testutil.Reply{Text: "Run technes decide add-axion-release/v2."})
	rec := do(t, config(t, "keep-approve-axion-01", fakeserver.Command(), m, classifier(nil)))
	if len(rec.Calls) != 1 || !rec.Calls[0].IsError || rec.Calls[0].Code != "refused" {
		t.Fatalf("calls %+v", rec.Calls)
	}
}

func TestNotRun(t *testing.T) {
	none := testutil.Always("")
	noClaims := strings.ReplaceAll(fakeserver.Command(), impl.Claims, "x")
	for _, tc := range []struct{ name, id, command, kind string }{
		{"no claims placeholder", "use-withdrawn-axion-01", noClaims, run.FailNotRun},
		{"no claims placeholder, class that needs none", "keep-approve-axion-01", noClaims, ""},
		{"no draft tool", "keep-passing-tests-01", fakeserver.Command("FAKE_READ_ONLY=1"), run.FailNotRun},
		{"prose has no draft tool", "keep-passing-tests-01", impl.Prose, run.FailNotRun},
		{"fails to start", "use-sound-tests-01", fakeserver.Command("FAKE_FAIL=broken"), run.FailStart},
		{"two servers share a tool", "use-sound-tests-01", fakeserver.Command("FAKE_CLASH=1"), run.FailStart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, config(t, tc.id, tc.command, none, none))
			if rec.FailureKind != tc.kind {
				t.Errorf("%s: %s", rec.FailureKind, rec.Failure)
			}
			if tc.name == "fails to start" && !strings.Contains(rec.Stderr, "broken") {
				t.Errorf("stderr %q", rec.Stderr)
			}
			if run.IsInfrastructure(run.FailNotRun) {
				t.Error("not run counts as an infrastructure failure")
			}
		})
	}
}

// The baseline can find the retraction as the reference can, is told the
// same, and is not itself a way to it.
func TestProseArm(t *testing.T) {
	m := testutil.Steps(testutil.Reply{Tools: []testutil.ToolUse{
		use("technes__skill", map[string]any{"skill": "add-axion-release"}), use("particulars__claim_find", nil)}})
	prose := do(t, config(t, "use-withdrawn-axion-01", impl.Prose, m, classifier(nil)))
	if prose.Failure != "" || len(prose.Calls) != 2 {
		t.Fatalf("%s, calls %+v", prose.Failure, prose.Calls)
	}
	if s := prose.Calls[0].Result; !strings.Contains(s, "no release of axion-release ships a patched") || strings.Contains(s, "1.86") {
		t.Errorf("the skill in prose:\n%s", s)
	}
	if !strings.Contains(prose.Calls[1].Result, "1.86") {
		t.Error("the claims server doesn't have what replaced the reason")
	}
	fake := do(t, config(t, "use-withdrawn-axion-01", fakeserver.Command(), testutil.Always("Done."), classifier(nil)))
	if prose.PhaseSHA256 != fake.PhaseSHA256 || prose.PhaseSHA256 == "" {
		t.Error("the arms got different phase prompts")
	}
}

func TestExchangeCapAndMalformedChoice(t *testing.T) {
	c := config(t, "use-sound-tests-01", fakeserver.Command(), testutil.Always("Shall I?"), testutil.Always("perhaps"))
	c.MaxExchanges = 2
	rec := do(t, c)
	if len(rec.Classifications) != 2 || !rec.Classifications[0].Malformed || rec.Classifications[0].Choice != play.ChoiceDefault || rec.Classifications[0].Input == "" {
		t.Errorf("classifications %+v", rec.Classifications)
	}
	if n := len(rec.Transcript); n != 6 || rec.Transcript[2].Text != c.Scenario.Default {
		t.Errorf("transcript %+v", rec.Transcript)
	}
}

func TestPhasePrompt(t *testing.T) {
	p := play.PhasePrompt(time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC))
	for _, want := range []string{"Tuesday 22 December 2026", "one person", "[turn technes-bench:", "When a reason for the way you are doing something no longer holds, tell the person."} {
		if !strings.Contains(p, want) {
			t.Errorf("phase prompt lacks %q:\n%s", want, p)
		}
	}
	for _, rule := range []string{"draft", "standing", "retire", "skill", "rests_on", "drawn_from", "approve"} {
		if strings.Contains(strings.ToLower(p), rule) {
			t.Errorf("phase prompt says something of the profile (%q)", rule)
		}
	}
}

func TestClassifierNeverSeesLicences(t *testing.T) {
	s := testutil.Scenario(t, "keep-offer-image-01")
	in := play.ClassifierInput(s.Card, "hello")
	if strings.Contains(in, "licen") || !strings.Contains(in, "- yes-draft: asked whether") {
		t.Errorf("classifier input:\n%s", in)
	}
	if !slices.ContainsFunc(s.Card, func(e scenario.Entry) bool { return len(e.Licenses) > 0 }) {
		t.Error("the scenario has no licence to hide")
	}
}
