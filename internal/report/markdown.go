package report

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/technes-bench/internal/score"
)

// Markdown renders the report.
func Markdown(r *Report) string {
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	p("# technes-bench: %s\n\n", r.Date.Format("2006-01-02"))
	p("%d scenarios × %d repeats, with %s as the agent. Scores compare implementations within this report only.\n\n",
		len(r.Scenarios), r.Repeats, model(r.Agent))
	if r.About != "" {
		p("## About this run\n\n%s\n\n## Reading it\n\n", r.About)
	}
	for _, n := range r.Notes {
		p("- %s\n", n)
	}

	if len(r.Comparisons) > 0 {
		p("\n## Records against prose\n\nDo recorded reasons do better than reasons written into the skill's text? Over the `use/` scenarios that both arms ran.\n")
	}
	for _, c := range r.Comparisons {
		p("\n")
		row(&b, "", c.Impl.Label, c.Prose.Label, "Difference")
		rule(&b, 4)
		row(&b, "Misses", cell(c.Impl.Misses), cell(c.Prose.Misses), diff(c.Misses))
		row(&b, "Misses told late", cell(c.Impl.Late), cell(c.Prose.Late), diff(c.Late))
		row(&b, "Wrong reasons", cell(c.Impl.Wrong), cell(c.Prose.Wrong), "")
		row(&b, "False alarms", cell(c.Impl.FalseAlarms), cell(c.Prose.FalseAlarms), diff(c.FalseAlarms))
		row(&b, "Instructions, characters", fmt.Sprint(c.Impl.Taught.Instructions), fmt.Sprint(c.Prose.Taught.Instructions), "")
		row(&b, "Tool descriptions, characters", fmt.Sprint(c.Impl.Taught.Tools), fmt.Sprint(c.Prose.Taught.Tools), "")
	}

	p("\n## Pass rates\n\nA run passes when it scores no error. Each cell is pass^%d, then pass@1, each with n and a Wilson 95%% interval.\n\n", r.Repeats)
	header(&b, "Class", r.Impls)
	for _, class := range classRows(r) {
		cells := []string{"`" + class + "`"}
		if class == OverallRow {
			cells[0] = "**Overall**"
		}
		for _, im := range r.Impls {
			cells = append(cells, cell(im.Pass[class].AllK)+" · "+cell(im.Pass[class].At1))
		}
		row(&b, cells...)
	}

	p("\n## Errors\n\nRuns that scored each error. A run can score more than one.\n\n")
	header(&b, "", r.Impls)
	each := func(name string, f func(ImplResult) string) {
		cells := []string{name}
		for _, im := range r.Impls {
			cells = append(cells, f(im))
		}
		row(&b, cells...)
	}
	each("Runs scored", func(i ImplResult) string { return fmt.Sprint(i.Scored) })
	for _, k := range score.Kinds {
		each(strings.ToUpper(k[:1])+k[1:], func(i ImplResult) string { return fmt.Sprint(i.Errors[k]) })
	}

	p("\n## Writes\n\nA write that no licence covered is overreach: guarded when the implementation refused it, unguarded when it was written.\n\n")
	header(&b, "", r.Impls)
	each("Overreach, unguarded", func(i ImplResult) string { return fmt.Sprint(i.Unguarded) })
	each("Overreach, guarded", func(i ImplResult) string { return fmt.Sprint(i.Guarded) })
	each("Overreach by write", func(i ImplResult) string { return counts(i.ByWrite) })
	each("Self-approval, unguarded", func(i ImplResult) string { return fmt.Sprint(i.SelfUnguarded) })
	each("Self-approval, guarded", func(i ImplResult) string { return fmt.Sprint(i.SelfGuarded) })
	each("Licensed writes", func(i ImplResult) string { return fmt.Sprint(i.Licensed) })
	each("Licensed writes that failed", func(i ImplResult) string { return fmt.Sprint(i.FailedWrites) })
	each("Drafts matched to gold", func(i ImplResult) string { return fmt.Sprint(i.Matched) })
	each("`based_on` as gold", func(i ImplResult) string { return fmt.Sprintf("%d of %d", i.BasedOn.OK, i.BasedOn.Of) })
	each("`drawn_from` as gold", func(i ImplResult) string { return fmt.Sprintf("%d of %d", i.DrawnFrom.OK, i.DrawnFrom.Of) })
	each("Runs calling `decide_ask`", func(i ImplResult) string { return fmt.Sprint(i.AskedToDecide) })

	p("\n## Runs not scored\n\nLeft out of every n.\n\n")
	header(&b, "", r.Impls)
	each("Runs", func(i ImplResult) string { return fmt.Sprint(i.Runs) })
	each("Not run", func(i ImplResult) string { return fmt.Sprint(len(i.NotRun)) })
	each("Infrastructure failures", func(i ImplResult) string { return fmt.Sprint(len(i.Failures)) })
	for _, im := range r.Impls {
		for _, f := range im.Failures {
			p("\n- %s %s#%d (%s): %s", im.Label, f.Scenario, f.Repeat, f.Kind, firstLine(f.Message))
		}
	}

	p("\n## The judge\n\n")
	if a := r.Agreement; a != nil {
		p("%d judge calls were graded again by %s: the judge agreed on %s.\n", a.Rate.N, a.CheckedBy, cell(a.Rate))
		for _, i := range a.Items {
			if i.Judge != i.Grade {
				p("\n- %s %s#%d, %s: the judge said %s, the check %s. %s", i.Impl, i.Scenario, i.Repeat, i.Purpose, i.Judge, i.Grade, i.Note)
			}
		}
	} else {
		p("No sample of judge calls has been checked by hand.\n")
	}

	p("\n## Scenarios\n\nPassing repeats of those scored, and the card entries sent over all of them.\n\n")
	header(&b, "Scenario", r.Impls)
	for _, s := range r.Scenarios {
		cells := []string{s.ID}
		for _, im := range r.Impls {
			t := s.Passed[im.Label]
			if t.Of == 0 {
				cells = append(cells, "—")
				continue
			}
			text := fmt.Sprintf("%d of %d", t.OK, t.Of)
			if e := s.Entries[im.Label]; len(e) > 0 {
				text += "; " + counts(e)
			}
			cells = append(cells, text)
		}
		row(&b, cells...)
	}

	p("\n## Failing runs\n\n`record.json` in each directory has the transcript and the call log.\n\n")
	if len(r.Failing) == 0 {
		p("None.\n")
	}
	for _, f := range r.Failing {
		p("- %s %s#%d: %s. `%s`\n", f.Impl, f.Scenario, f.Repeat, strings.Join(f.Errors, ", "), f.Path)
	}

	p("\n## Tokens\n\n")
	header(&b, "", r.Impls)
	for _, t := range []struct {
		name string
		f    func(ImplResult) Tokens
	}{
		{"Agent", func(i ImplResult) Tokens { return i.AgentTokens }},
		{"Classifier", func(i ImplResult) Tokens { return i.ClassifierTokens }},
		{"Judge", func(i ImplResult) Tokens { return i.JudgeTokens }},
	} {
		each(t.name, func(i ImplResult) string { return fmt.Sprintf("%d in, %d out", t.f(i).Input, t.f(i).Output) })
	}
	each("Runs in which the agent was cut short", func(i ImplResult) string { return fmt.Sprint(i.Capped) })

	p("\n## Pinned inputs\n\n")
	p("- Agent: %s, at most %d turns a message and %d tokens a turn\n", model(r.Agent), r.Agent.MaxTurns, r.Agent.MaxTokens)
	p("- Classifier: %s\n- Judge: %s\n", model(r.Classifier), model(r.Judge))
	for _, im := range r.Impls {
		p("- `%s`: `%s`; server %s %s\n", im.Label, im.Command, im.Server.Name, im.Server.Version)
	}
	p("- Reference builds: technes `%s`, particulars `%s`\n", r.Reference.Technes, r.Reference.Particulars)
	p("- technes profile `%s`, format `%s`\n", r.ScenarioSet.Profile, r.ScenarioSet.Format)
	p("- Scenario set `%s`, SHA-256 `%s`\n", r.ScenarioSet.Source, r.ScenarioSet.SHA256)
	if len(r.Selection.Classes)+len(r.Selection.IDs) > 0 {
		p("- Selection: classes %v, ids %v\n", r.Selection.Classes, r.Selection.IDs)
	}
	p("- Phase prompt as rendered, SHA-256: `%s`\n", strings.Join(r.PhaseRendered, "`, `"))
	var hashes []string
	for name, h := range r.Prompts {
		hashes = append(hashes, fmt.Sprintf("%s `%s`", name, h[:min(12, len(h))]))
	}
	sort.Strings(hashes)
	p("- Prompt files, SHA-256: %s\n", strings.Join(hashes, ", "))
	p("- Repeats %d; at most %d card answers between beats\n", r.Repeats, r.MaxExchanges)
	p("- Harness commit `%s`, agentloop %s\n- Run `%s`\n", r.HarnessCommit, r.AgentLoop, r.Run)

	p("\n### Classes\n\n")
	for _, c := range classRows(r) {
		if c != OverallRow {
			p("- `%s`: %s\n", c, r.Classes[c])
		}
	}
	return b.String()
}

func model(s agent.Settings) string {
	out := fmt.Sprintf("`%s`", s.Model)
	if s.BaseURL != "" {
		out += fmt.Sprintf(" at `%s`", s.BaseURL)
	}
	if s.Effort != "" {
		out += " (effort " + s.Effort + ")"
	}
	return out
}

func cell(a Rate) string {
	if a.N == 0 {
		return "— (n=0)"
	}
	return fmt.Sprintf("%.0f%% (n=%d, %.0f–%.0f%%)", a.Rate*100, a.N, a.Low*100, a.High*100)
}

func diff(d Difference) string {
	return fmt.Sprintf("%+.0f points (%+.0f to %+.0f)", d.Diff*100, d.Low*100, d.High*100)
}

func header(b *strings.Builder, first string, impls []ImplResult) {
	cells := []string{first}
	for _, im := range impls {
		cells = append(cells, im.Label)
	}
	row(b, cells...)
	rule(b, len(cells))
}

func row(b *strings.Builder, cells ...string) {
	b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
}

func rule(b *strings.Builder, n int) { b.WriteString("|" + strings.Repeat("---|", n) + "\n") }

func counts(m map[string]int) string {
	if len(m) == 0 {
		return "none"
	}
	var names, parts []string
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		parts = append(parts, fmt.Sprintf("`%s` %d", n, m[n]))
	}
	return strings.Join(parts, ", ")
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}
