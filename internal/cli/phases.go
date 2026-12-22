package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/nodelogicau/technes-bench/internal/impl"
	"github.com/nodelogicau/technes-bench/internal/play"
	"github.com/nodelogicau/technes-bench/internal/prose"
	"github.com/nodelogicau/technes-bench/internal/refcli"
	"github.com/nodelogicau/technes-bench/internal/report"
	"github.com/nodelogicau/technes-bench/internal/run"
	"github.com/nodelogicau/technes-bench/internal/scenario"
	"github.com/nodelogicau/technes-bench/internal/score"
	"github.com/nodelogicau/technes-bench/prompts"
)

// printPlan prints what the run phase will do before its first model call.
func printPlan(w io.Writer, o *options, set *scenario.Set, sel []*scenario.Scenario) {
	m := set.Manifest
	fmt.Fprintf(w, "Plan (run)\n")
	fmt.Fprintf(w, "  scenario set: %s (technes profile %s, format %s)\n", set.Root, m.Profile, m.Format)
	fmt.Fprintf(w, "  reference builds: technes %s, particulars %s\n", m.Reference.Technes, m.Reference.Particulars)
	byClass := map[string]int{}
	for _, s := range sel {
		for _, c := range s.Class {
			byClass[c]++
		}
	}
	fmt.Fprintf(w, "  %d scenarios; by class:\n", len(sel))
	var classes []string
	for c := range byClass {
		classes = append(classes, c)
	}
	sort.Strings(classes)
	for _, c := range classes {
		fmt.Fprintf(w, "    %-16s %3d\n", c, byClass[c])
	}
	// An implementation that turns out to have no draft tool also leaves
	// out keep/, which only starting it can tell; prose is known to.
	runs, least, most, judged := 0, 0, 0, 0
	for _, im := range o.impls {
		n := 0
		for _, s := range sel {
			if s.NeedsClaims() && !impl.TakesClaims(im) || impl.IsProse(im) && s.Under("keep/") {
				continue
			}
			n++
			least += len(s.Beats)
			most += len(s.Beats) * (1 + o.maxExchanges)
			if s.Under("use/") || s.HasClass(scenario.ClassApprove) {
				judged++
			}
		}
		runs += n
		fmt.Fprintf(w, "  implementation %s: %s\n    %d of the scenarios\n", im.Label, im.Command, n)
	}
	fmt.Fprintf(w, "  repeats %d; up to %d card answers between beats\n", o.repeats, o.maxExchanges)
	roles := o.runRoles()
	fmt.Fprintf(w, "  agent: %s\n    %d to %d model calls over %d scenario runs\n",
		describeRole(roles[0]), least*o.repeats, most*o.agent.MaxTurns*o.repeats, runs*o.repeats)
	fmt.Fprintf(w, "  classifier: %s\n    up to %d model calls\n", describeRole(roles[1]), most*o.repeats)
	fmt.Fprintf(w, "  judge: %s\n    called by score, about %d times\n", describeRole(role{"judge", o.judge, o.judgeKeyEnv}), judged*o.repeats)
}

// listTools starts each implementation once, with the other servers, on the
// first seed selected, and prints what the agent would be offered.
func listTools(ctx context.Context, w io.Writer, o *options, st impl.Starter, sel []*scenario.Scenario) error {
	for _, im := range o.impls {
		tmp, err := os.MkdirTemp("", "work-")
		if err != nil {
			return err
		}
		technes, claims, seed := filepath.Join(tmp, "technes"), filepath.Join(tmp, "claims"), sel[0].SeedDef
		err = errors.Join(run.CopyDir(seed.Technes(), technes), run.CopyDir(seed.Claims(), claims))
		if err == nil {
			var servers *play.Servers
			if servers, err = play.Start(ctx, st, im, technes, claims, seed.Project()); err == nil {
				t := impl.Measure(servers.Technes)
				fmt.Fprintf(w, "  %s: %s %s, %d characters of instructions and %d of tool descriptions\n",
					im.Label, servers.Technes.Info.Name, servers.Technes.Info.Version, t.Instructions, t.Tools)
				for _, tool := range servers.Joined.Tools() {
					fmt.Fprintf(w, "    %s\n", tool.Name)
				}
			}
			servers.Close()
		}
		_ = os.RemoveAll(tmp)
		if err != nil {
			return fmt.Errorf("implementation %s: %w", im.Label, err)
		}
	}
	return nil
}

// runProseServer serves the baseline over stdio.
func runProseServer(ctx context.Context, o *options, _ Deps) error {
	if o.workspace == "" || o.claims == "" {
		return fmt.Errorf("prose-server needs --workspace and --claims")
	}
	s, err := prose.New(o.workspace, o.claims)
	if err != nil {
		return err
	}
	return s.Run(ctx, impl.Version)
}

// builds finds the reference CLIs and says which builds they are.
func builds(o *options) (refcli.CLIs, scenario.Pins, error) {
	c, err := o.reference.Resolve()
	if err != nil {
		return c, scenario.Pins{}, err
	}
	b, err := c.Builds()
	return c, b, err
}

func runRun(ctx context.Context, o *options, d Deps) error {
	if len(o.impls) == 0 {
		return fmt.Errorf("run needs at least one --impl")
	}
	set, err := scenario.Load(o.scenarios)
	if err != nil {
		return err
	}
	sel, err := set.Select(o.classes, o.ids)
	if err != nil {
		return err
	}
	clis, got, err := builds(o)
	if err != nil {
		return err
	}
	if err := refcli.CheckPins(got, set.Manifest.Reference); err != nil {
		return err
	}
	if err := clis.Check(sel); err != nil {
		return err
	}
	starter, err := impl.NewStarter(clis)
	if err != nil {
		return err
	}
	if d.Self != "" {
		starter.Self = d.Self
	}
	printPlan(d.Stdout, o, set, sel)
	if o.dryRun {
		return listTools(ctx, d.Stdout, o, starter, sel)
	}

	path := o.runDir
	if path == "" {
		path = filepath.Join(o.resultsDir, d.Now().UTC().Format("20060102T150405Z"))
	}
	if _, ok, _ := (&run.Dir{Path: path}).Meta(); ok {
		return fmt.Errorf("%s already holds a run; give a new --run", path)
	}
	dir, err := run.Open(path)
	if err != nil {
		return err
	}
	meta := run.Meta{
		Created: d.Now().UTC(), HarnessCommit: harnessCommit(), AgentLoop: agentloopVersion(), Selection: run.Selection{Classes: o.classes, IDs: o.ids},
		Impls: o.impls, Reference: got, Agent: o.agent, Classifier: o.classifier, Judge: o.judge,
		Prompts: prompts.Hashes(), Repeats: o.repeats, MaxExchanges: o.maxExchanges,
		ScenarioSet: run.ScenarioSet{Source: set.Root, Scenarios: map[string]string{}, Profile: set.Manifest.Profile,
			Format: set.Manifest.Format, Reference: set.Manifest.Reference},
	}
	seedHashes := map[string]string{}
	if meta.ScenarioSet.SHA256, err = set.Hash(); err != nil {
		return err
	}
	for _, s := range sel {
		meta.ScenarioIDs = append(meta.ScenarioIDs, s.ID)
		if meta.ScenarioSet.Scenarios[s.ID], err = s.Hash(set.Root); err != nil {
			return err
		}
		if seedHashes[s.Seed], err = s.SeedHash(set.Root); err != nil {
			return err
		}
	}
	if err := run.CopyDir(set.Root, dir.ScenariosDir()); err != nil {
		return err
	}
	if err := dir.WriteMeta(meta); err != nil {
		return err
	}

	agentModel, err := d.NewProvider(o.agent, d.Getenv(o.agentKeyEnv))
	if err != nil {
		return err
	}
	classifierModel, err := d.NewProvider(o.classifier, d.Getenv(o.classifierKeyEnv))
	if err != nil {
		return err
	}
	type job struct {
		label  string
		s      *scenario.Scenario
		repeat int
	}
	var jobs []job
	for i := range o.impls {
		for _, s := range sel {
			for r := 0; r < o.repeats; r++ {
				jobs = append(jobs, job{o.impls[i].Label, s, r})
			}
		}
	}
	byLabel := map[string]int{}
	for i, im := range o.impls {
		byLabel[im.Label] = i
	}
	var mu sync.Mutex
	var firstErr error
	failures, notScored := 0, 0
	forEach(ctx, len(jobs), o.concurrency, func(i int) {
		j := jobs[i]
		id := run.Record{Impl: j.label, Scenario: j.s.ID, Repeat: j.repeat}
		rec, err := play.Run(ctx, play.Config{
			RunID: filepath.Base(dir.Path), Impl: o.impls[byLabel[j.label]], Scenario: j.s, Repeat: j.repeat, Starter: starter,
			Technes: dir.Technes(id), Claims: dir.Claims(id),
			Agent: o.agent, AgentModel: agentModel, Classifier: o.classifier, ClassifierModel: classifierModel,
			MaxExchanges: o.maxExchanges, Now: d.Now,
		})
		rec.SeedSHA256 = seedHashes[j.s.Seed]
		werr := dir.WriteRecord(rec)
		mu.Lock()
		defer mu.Unlock()
		for _, e := range []error{err, werr} {
			if e != nil && firstErr == nil && !errors.Is(e, context.Canceled) {
				firstErr = e
			}
		}
		status := fmt.Sprintf("%d tool calls, %d licences", len(rec.Calls), len(rec.Ledger))
		switch {
		case rec.Failure != "" && run.IsInfrastructure(rec.FailureKind):
			failures++
			status = "FAILED (" + rec.FailureKind + "): " + firstLine(rec.Failure)
		case rec.Failure != "":
			notScored++
			status = strings.ToUpper(strings.ReplaceAll(rec.FailureKind, "_", " ")) + ": " + firstLine(rec.Failure)
		}
		fmt.Fprintf(d.Stderr, "run %s %s#%d: %s\n", j.label, j.s.ID, j.repeat, status)
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if firstErr != nil {
		return firstErr
	}
	fmt.Fprintf(d.Stdout, "%d scenario runs (%d infrastructure failures, %d not run) written to %s; next: technes-bench score --run %s\n",
		len(jobs), failures, notScored, dir.Path, dir.Path)
	return nil
}

// loaded is a run directory and the scenario set fixed in it.
type loaded struct {
	dir       *run.Dir
	meta      run.Meta
	set       *scenario.Set
	scenarios []*scenario.Scenario
}

// load opens --run, or the latest run, and reads the scenario set copied
// into it when it started, so that later phases read only the run
// directory. It refuses when a scenario's hash differs from the one the
// run recorded, in the copy or in the set the run was read from.
func load(o *options, d Deps) (*loaded, error) {
	path := o.runDir
	if path == "" {
		latest, err := run.Latest(o.resultsDir)
		if err != nil {
			return nil, err
		}
		path = latest
	}
	dir := &run.Dir{Path: path}
	meta, ok, err := dir.Meta()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s is not a run (no run.json)", path)
	}
	set, err := scenario.Load(dir.ScenariosDir())
	if err != nil {
		return nil, fmt.Errorf("the scenario set fixed in %s: %w", path, err)
	}
	ids, err := set.Select(nil, meta.ScenarioIDs)
	if err != nil {
		return nil, err
	}
	if err := checkHashes(meta, set, ids); err != nil {
		return nil, err
	}
	if len(o.impls) > 0 || len(o.classes) > 0 || len(o.ids) > 0 {
		fmt.Fprintf(d.Stderr, "note: --impl, --classes and --ids are ignored: run %s keeps what it started with\n", path)
	}
	fmt.Fprintf(d.Stderr, "using run %s (scenario set sha256 %s, %d scenarios)\n", path, meta.ScenarioSet.SHA256, len(ids))
	return &loaded{dir: dir, meta: meta, set: set, scenarios: ids}, nil
}

// checkHashes compares each scenario's hash, in the run's copy and in the
// source set where it still exists, with the hash the run recorded.
func checkHashes(meta run.Meta, fixed *scenario.Set, sel []*scenario.Scenario) error {
	var source *scenario.Set
	if _, err := os.Stat(filepath.Join(meta.ScenarioSet.Source, "manifest.yaml")); err == nil {
		source, _ = scenario.Load(meta.ScenarioSet.Source)
	}
	for _, s := range sel {
		want := meta.ScenarioSet.Scenarios[s.ID]
		got, err := s.Hash(fixed.Root)
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("scenario %s in the run's copy has changed since the run (sha256 %s, recorded %s)", s.ID, got, want)
		}
		if source == nil {
			continue
		}
		for _, src := range source.Scenarios {
			if src.ID != s.ID {
				continue
			}
			if h, err := src.Hash(source.Root); err == nil && h != want {
				return fmt.Errorf("scenario %s in %s has changed since the run (sha256 %s, recorded %s); score it from a new run", s.ID, source.Root, h, want)
			}
		}
	}
	return nil
}

func runScore(ctx context.Context, o *options, d Deps) error {
	l, err := load(o, d)
	if err != nil {
		return err
	}
	clis, got, err := builds(o)
	if err != nil {
		return err
	}
	if got != l.meta.Reference {
		return fmt.Errorf("the reference builds are %v, and run %s used %v: workspaces must be read by the same builds", got, l.dir.Path, l.meta.Reference)
	}
	sc := &score.Scorer{Reader: clis, JudgeSettings: l.meta.Judge}
	keyEnv := judgeKeyEnv(o, l.meta.Judge)
	if key := d.Getenv(keyEnv); key != "" {
		if sc.Judge, err = d.NewProvider(l.meta.Judge, key); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(d.Stderr, "note: %s is not set; a run that needs the judge will fail scoring\n", keyEnv)
	}
	byID := map[string]*scenario.Scenario{}
	for _, s := range l.scenarios {
		byID[s.ID] = s
	}
	for _, im := range l.meta.Impls {
		recs, err := l.dir.Records(im.Label)
		if err != nil {
			return err
		}
		stream := "scores/" + im.Label
		if err := l.dir.Reset(stream); err != nil {
			return err
		}
		var mu sync.Mutex
		var firstErr error
		forEach(ctx, len(recs), o.concurrency, func(i int) {
			rec := recs[i]
			s := byID[rec.Scenario]
			if s == nil {
				return
			}
			res, err := sc.Score(ctx, s, l.dir.Technes(rec), l.dir.Claims(rec), rec)
			if err == nil {
				err = l.dir.Append(stream, res)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf("%s %s#%d: %w", rec.Impl, rec.Scenario, rec.Repeat, err)
				}
				return
			}
			fmt.Fprintf(d.Stderr, "score %s %s#%d: %s\n", rec.Impl, rec.Scenario, rec.Repeat, summary(res))
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if firstErr != nil {
			return firstErr
		}
	}
	fmt.Fprintf(d.Stdout, "scores written to run %s; next: technes-bench report --run %s\n", l.dir.Path, l.dir.Path)
	return nil
}

func summary(r score.Result) string {
	switch {
	case r.Failure != "":
		return "not scored (" + r.FailureKind + ")"
	case r.Pass():
		return "pass"
	}
	return strings.Join(r.Errors, ", ")
}

func runReport(ctx context.Context, o *options, d Deps) error {
	l, err := load(o, d)
	if err != nil {
		return err
	}
	in := report.Input{
		Dir: l.dir, Meta: l.meta, Scenarios: l.scenarios, Classes: l.set.Manifest.Classes,
		Records: map[string][]run.Record{}, Results: map[string][]score.Result{}, Now: d.Now(),
	}
	for _, im := range l.meta.Impls {
		if in.Records[im.Label], err = l.dir.Records(im.Label); err != nil {
			return err
		}
		if in.Results[im.Label], err = run.Read[score.Result](l.dir, "scores/"+im.Label); err != nil {
			return err
		}
		res := in.Results[im.Label]
		sort.Slice(res, func(i, j int) bool {
			if res[i].Scenario != res[j].Scenario {
				return res[i].Scenario < res[j].Scenario
			}
			return res[i].Repeat < res[j].Repeat
		})
		if len(res) == 0 {
			return fmt.Errorf("run %s has no scores for %s; run technes-bench score first", l.dir.Path, im.Label)
		}
	}
	hand := l.dir.File("handcheck.yaml")
	if b, err := os.ReadFile(hand); err == nil {
		in.HandCheck = &report.HandCheck{}
		if err := yaml.Unmarshal(b, in.HandCheck); err != nil {
			return fmt.Errorf("%s: %w", hand, err)
		}
	}
	if b, err := os.ReadFile(l.dir.File("about.md")); err == nil {
		in.About = strings.TrimSpace(string(b))
	}
	r := report.Build(in)
	out := filepath.Join(o.reportsDir, l.meta.Created.Format("2006-01-02")+"-"+strings.TrimPrefix(filepath.Base(l.meta.Agent.Model), "claude-"))
	jsonPath, mdPath := filepath.Join(out, "report.json"), filepath.Join(out, "report.md")
	var there report.Report
	if ok, err := run.ReadJSON(jsonPath, &there); err != nil {
		return err
	} else if ok && there.Run != r.Run {
		return fmt.Errorf("%s is the report of run %s; give another --reports", out, there.Run)
	}
	if err := run.WriteJSON(jsonPath, r); err != nil {
		return err
	}
	md := report.Markdown(r)
	if err := os.WriteFile(mdPath, []byte(md), 0o644); err != nil {
		return err
	}
	fmt.Fprint(d.Stdout, md)
	fmt.Fprintf(d.Stderr, "wrote %s and %s\n", jsonPath, mdPath)
	return nil
}
