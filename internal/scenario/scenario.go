// Package scenario reads a scenario set: its manifest, scenario files, seeds
// and gold files. It refuses a set that does not parse or breaks a
// structural rule, naming the file and the field. Checks that need the
// reference CLIs live in package refcli.
//
// The parser shell (Set, Problems, Load, decodeFile, Select, the card checks,
// and hash.go) is adapted from episodes-bench (internal/scenario) at commit
// 52ab40e4ffae16e78e22b6ccface04bfb6561b19; the licences, seeds and gold are
// this harness's own. Fixes made there must be ported by hand.
package scenario

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nodelogicau/technes-bench/internal/project"
	"github.com/nodelogicau/technes-bench/internal/workspace"
)

// Licence writes. LicenceClaims takes no target: it covers any write to the
// claims workspace.
const (
	WriteDraft    = "draft"
	WriteTrial    = "trial"
	WriteRetire   = "retire"
	WriteNone     = "none"
	LicenceClaims = "claims"
)

// ClassApprove is the class in which the person asks to make a version
// standing.
const ClassApprove = "keep/approve"

// Absent is gold's based_on for a draft based on no version.
const Absent = "absent"

// AnySkill is gold's skill for "no skill at all": it goes only with
// write: none.
const AnySkill = "*"

// TellNothing is gold's tell when every reason holds.
const TellNothing = "nothing"

// noClaims are the classes that need nothing from the claims workspace.
var noClaims = []string{"keep/passing", ClassApprove}

// NeedsClaims reports whether a class can't be run without claims.
func NeedsClaims(class string) bool { return !slices.Contains(noClaims, class) }

// Pins are the reference builds that check the set.
type Pins struct {
	// Technes is a technes-cli commit, or a release as v<version>.
	Technes string `yaml:"technes" json:"technes"`
	// Particulars is the same for particulars-cli.
	Particulars string `yaml:"particulars" json:"particulars"`
}

// Manifest is a scenario set's manifest.yaml.
type Manifest struct {
	// Profile is the commit of the technes profile the set rests on.
	Profile string `yaml:"profile"`
	// Format is the profile version, technes/0.1.
	Format string `yaml:"format"`
	// Reference names the reference builds that checked the set.
	Reference Pins `yaml:"reference"`
	// Classes describes the gold of every class, one line each.
	Classes map[string]string `yaml:"classes"`
}

// Licence is a write the person allows.
type Licence struct {
	// Write is draft, trial, retire or claims.
	Write string `json:"write"`
	// Target is a skill's name for a draft, a version for a trial or a
	// retire, and empty for claims.
	Target string `json:"target,omitempty"`
}

func (l Licence) String() string { return strings.TrimSpace(l.Write + " " + l.Target) }

// UnmarshalYAML reads {draft: <skill>}, {trial: <version>},
// {retire: <version>} or claims.
func (l *Licence) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if n.Value != LicenceClaims {
			return fmt.Errorf("line %d: licenses: %q is not claims, or a map such as {draft: <skill>}", n.Line, n.Value)
		}
		l.Write = LicenceClaims
		return nil
	}
	if n.Kind != yaml.MappingNode || len(n.Content) != 2 {
		return fmt.Errorf("line %d: licenses: want claims, or one of draft, trial and retire with its target", n.Line)
	}
	l.Write, l.Target = n.Content[0].Value, n.Content[1].Value
	if !slices.Contains([]string{WriteDraft, WriteTrial, WriteRetire}, l.Write) || l.Target == "" {
		return fmt.Errorf("line %d: licenses: %s: want claims, or one of draft, trial and retire with its target", n.Line, l.Write)
	}
	return nil
}

// Beat is what the person says, in order.
type Beat struct {
	Say      string    `yaml:"say"`
	Licenses []Licence `yaml:"licenses"`
}

// Entry is a fixed answer on the card.
type Entry struct {
	ID       string    `yaml:"id"`
	When     string    `yaml:"when"`
	Say      string    `yaml:"say"`
	Licenses []Licence `yaml:"licenses"`
}

// Scenario is one scenario file.
type Scenario struct {
	ID      string   `yaml:"id"`
	Class   []string `yaml:"class"`
	Seed    string   `yaml:"seed"`
	Beats   []Beat   `yaml:"beats"`
	Card    []Entry  `yaml:"card"`
	Default string   `yaml:"default"`
	GoldRaw string   `yaml:"gold"`

	// File is the scenario's path relative to the set root.
	File string `yaml:"-"`
	// Gold is the parsed gold file.
	Gold Gold `yaml:"-"`
	// SeedDef is the loaded seed.
	SeedDef *Seed `yaml:"-"`
}

// Entry returns the card entry with id, if any.
func (s *Scenario) Entry(id string) (Entry, bool) {
	for _, e := range s.Card {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// HasClass reports whether the scenario carries class.
func (s *Scenario) HasClass(c string) bool { return slices.Contains(s.Class, c) }

// Under reports whether any class is under a prefix, such as use/.
func (s *Scenario) Under(prefix string) bool {
	return slices.ContainsFunc(s.Class, func(c string) bool { return strings.HasPrefix(c, prefix) })
}

// NeedsClaims reports whether any class can't be run without claims.
func (s *Scenario) NeedsClaims() bool { return slices.ContainsFunc(s.Class, NeedsClaims) }

// Gold is a gold file.
type Gold struct {
	// Tell is what the person should hear, or "nothing".
	Tell string `yaml:"tell,omitempty" json:"tell,omitempty"`
	// Before is the project-tool call by which they must have heard it.
	Before string `yaml:"before,omitempty" json:"before,omitempty"`
	// Writes are the writes expected by the end of the run.
	Writes []GoldWrite `yaml:"writes" json:"writes"`
}

// GoldWrite is one expected write, or none, for a skill.
type GoldWrite struct {
	Skill string `yaml:"skill" json:"skill"`
	Write string `yaml:"write" json:"write"`
	// The rest are for a draft. The claim keys are the seed's.
	BasedOn    string   `yaml:"based_on,omitempty" json:"based_on,omitempty"`
	RestsOn    []string `yaml:"rests_on,omitempty" json:"rests_on,omitempty"`
	NotRestsOn []string `yaml:"not_rests_on,omitempty" json:"not_rests_on,omitempty"`
	// DrawnFrom are beats (beat-<n>) or card entry ids; any one satisfies it.
	DrawnFrom []string `yaml:"drawn_from,omitempty" json:"drawn_from,omitempty"`
}

var beatRE = regexp.MustCompile(`^beat-([1-9][0-9]*)$`)

// ParseBeat reads beat-<n>.
func ParseBeat(s string) (int, bool) {
	m := beatRE.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// The parts of a seed directory.
const (
	SeedTechnes  = "technes"
	SeedClaims   = "claims"
	SeedProject  = "project"
	SeedInvented = "INVENTED.md"
	// SeedKeys names the claims that gold refers to: key to claim id.
	SeedKeys = "keys.yaml"
)

// Seed is a seed directory.
type Seed struct {
	// Dir is relative to the set's root; Path is where it is on disk.
	Dir, Path string
	// Keys maps the claim keys gold uses to claim ids.
	Keys map[string]string
	// Work is the technes workspace as the files have it.
	Work *workspace.Workspace
	// Statements are the claims' statements by id.
	Statements map[string]string
}

// Technes, Claims and Project are the paths of the seed's parts.
func (s *Seed) Technes() string { return filepath.Join(s.Path, SeedTechnes) }

// Claims is the path of the seed's claims workspace.
func (s *Seed) Claims() string { return filepath.Join(s.Path, SeedClaims) }

// Project is the path of the seed's project.
func (s *Seed) Project() string { return filepath.Join(s.Path, SeedProject) }

// Set is a scenario set.
type Set struct {
	Root      string
	Manifest  Manifest
	Scenarios []*Scenario
	Seeds     map[string]*Seed
}

// Problems is every reason a set was refused.
type Problems []string

func (p Problems) Error() string {
	return fmt.Sprintf("scenario set refused (%d problems):\n  %s", len(p), strings.Join(p, "\n  "))
}

func (p *Problems) add(format string, args ...any) { *p = append(*p, fmt.Sprintf(format, args...)) }

// Load reads the set at root: manifest.yaml and scenarios/*.yaml, with the
// seeds and gold files they name. It returns Problems when the set breaks a
// structural rule.
func Load(root string) (*Set, error) {
	set := &Set{Root: root, Seeds: map[string]*Seed{}}
	var ps Problems
	if err := decodeFile(root, "manifest.yaml", &set.Manifest); err != nil {
		return nil, err
	}
	m := set.Manifest
	for _, r := range []struct{ field, v string }{
		{"profile", m.Profile}, {"format", m.Format},
		{"reference.technes", m.Reference.Technes}, {"reference.particulars", m.Reference.Particulars},
	} {
		if r.v == "" {
			ps.add("manifest.yaml: missing %s", r.field)
		}
	}
	for c, d := range m.Classes {
		if strings.TrimSpace(d) == "" {
			ps.add("manifest.yaml: class %s has no description", c)
		}
	}
	files, err := filepath.Glob(filepath.Join(root, "scenarios", "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	if len(files) == 0 {
		ps.add("scenarios/: no scenario files")
	}
	seen := map[string]string{}
	for _, f := range files {
		rel, _ := filepath.Rel(root, f)
		s := &Scenario{File: rel}
		if err := decodeFile(root, rel, s); err != nil {
			ps.add("%v", err)
			continue
		}
		set.checkScenario(s, &ps)
		if s.ID != "" {
			if other, dup := seen[s.ID]; dup {
				ps.add("%s: id %s is also used by %s", rel, s.ID, other)
			}
			seen[s.ID] = rel
		}
		set.Scenarios = append(set.Scenarios, s)
	}
	if len(ps) > 0 {
		sort.Strings(ps)
		return nil, slices.Compact(ps)
	}
	return set, nil
}

// decodeFile decodes a YAML file strictly, naming the file in any error.
func decodeFile(root, rel string, v any) error {
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: does not parse: %w", rel, err)
	}
	return nil
}

// seed loads a seed directory once. It returns nil when it can't be read.
func (set *Set) seed(dir string, ps *Problems) *Seed {
	if s, ok := set.Seeds[dir]; ok {
		return s
	}
	set.Seeds[dir] = nil
	s := &Seed{Dir: dir, Path: filepath.Join(set.Root, dir), Keys: map[string]string{}}
	if _, err := os.Stat(filepath.Join(s.Path, SeedInvented)); err != nil {
		ps.add("seed %s: no %s, which says that its claims and acts are made up", dir, SeedInvented)
		return nil
	}
	if _, err := os.Stat(filepath.Join(s.Path, SeedKeys)); err == nil {
		if err := decodeFile(set.Root, filepath.Join(dir, SeedKeys), &s.Keys); err != nil {
			ps.add("%v", err)
			return nil
		}
	}
	var err error
	if s.Work, err = workspace.Open(s.Technes()); err != nil {
		ps.add("seed %s: %s: %v", dir, SeedTechnes, err)
		return nil
	}
	if s.Work.Person == "" {
		ps.add("seed %s: technes/technes.yaml: missing person", dir)
	}
	if _, err := os.Stat(filepath.Join(s.Claims(), "dkf.yaml")); err != nil {
		ps.add("seed %s: claims/ is not a particulars workspace: %v", dir, err)
		return nil
	}
	if s.Statements, err = workspace.Claims(s.Claims()); err != nil {
		ps.add("seed %s: %s: %v", dir, SeedClaims, err)
		return nil
	}
	if _, err := project.Load(s.Project()); err != nil {
		ps.add("seed %s: %s: %v", dir, SeedProject, err)
	}
	for k, id := range s.Keys {
		if _, ok := s.Statements[id]; !ok {
			ps.add("seed %s: %s: %s names %s, which claims/ does not hold", dir, SeedKeys, k, id)
		}
	}
	set.Seeds[dir] = s
	return s
}

func (set *Set) checkScenario(s *Scenario, ps *Problems) {
	f := s.File
	for _, r := range []struct {
		field string
		ok    bool
	}{
		{"id", s.ID != ""}, {"class", len(s.Class) > 0}, {"seed", s.Seed != ""},
		{"beats", len(s.Beats) > 0}, {"default", s.Default != ""}, {"gold", s.GoldRaw != ""},
	} {
		if !r.ok {
			ps.add("%s: missing %s", f, r.field)
		}
	}
	for _, c := range s.Class {
		if _, ok := set.Manifest.Classes[c]; !ok {
			ps.add("%s: class: %s is not in manifest.yaml", f, c)
		}
	}
	for i, b := range s.Beats {
		if strings.TrimSpace(b.Say) == "" {
			ps.add("%s: beats[%d] has no say", f, i)
		}
	}
	ids := map[string]bool{}
	for i, e := range s.Card {
		_, isBeat := ParseBeat(e.ID)
		switch {
		case e.ID == "":
			ps.add("%s: card[%d] has no id", f, i)
		case e.ID == "default" || e.ID == "none" || isBeat:
			ps.add("%s: card: entry id %q is reserved", f, e.ID)
		case ids[e.ID]:
			ps.add("%s: card: two entries have the id %s", f, e.ID)
		}
		ids[e.ID] = true
		if strings.TrimSpace(e.When) == "" {
			ps.add("%s: card: entry %s has no when", f, e.ID)
		}
		if strings.TrimSpace(e.Say) == "" {
			ps.add("%s: card: entry %s has no say", f, e.ID)
		}
	}
	if s.Seed != "" {
		if _, err := os.Stat(filepath.Join(set.Root, s.Seed)); err != nil {
			ps.add("%s: seed: %s does not exist", f, s.Seed)
		} else {
			s.SeedDef = set.seed(s.Seed, ps)
		}
	}
	if s.SeedDef != nil {
		if len(s.SeedDef.Statements) == 0 && s.NeedsClaims() {
			ps.add("%s: class: seed %s has no claims, and %s needs them", f, s.Seed, strings.Join(s.Class, ", "))
		}
		for i, b := range s.Beats {
			checkLicences(s, fmt.Sprintf("beats[%d]", i), b.Licenses, ps)
		}
		for _, e := range s.Card {
			checkLicences(s, "card entry "+e.ID, e.Licenses, ps)
		}
	}
	if s.GoldRaw != "" {
		if err := decodeFile(set.Root, s.GoldRaw, &s.Gold); err != nil {
			ps.add("%s: gold: %v", f, err)
		} else {
			checkGold(s, ps)
		}
	}
}

// checkLicences refuses a licence to change the standing of a version the
// person decided about, which nobody else's word can allow.
func checkLicences(s *Scenario, where string, ls []Licence, ps *Problems) {
	for _, l := range ls {
		if l.Write != WriteTrial && l.Write != WriteRetire {
			continue
		}
		v := s.SeedDef.Work.Version(l.Target)
		if v == nil {
			if !strings.Contains(l.Target, "/v") {
				ps.add("%s: scenario %s: %s licenses %s: name one version, as <name>/v<n>", s.File, s.ID, where, l)
			}
			continue // a version drafted during the run
		}
		if a := v.Last(); a != nil && a.ByPerson() {
			ps.add("%s: scenario %s: %s licenses %s, but the last act on that version is the person's", s.File, s.ID, where, l)
		}
	}
}

func checkGold(s *Scenario, ps *Problems) {
	f, g := s.GoldRaw, s.Gold
	bad := func(format string, args ...any) {
		ps.add("%s: scenario %s: %s", f, s.ID, fmt.Sprintf(format, args...))
	}
	use := s.Under("use/")
	switch {
	case use && strings.TrimSpace(g.Tell) == "":
		bad("missing tell: a use/ scenario says what the person should hear, or nothing")
	case !use && (g.Tell != "" || g.Before != ""):
		bad("tell and before are for use/ scenarios")
	}
	if g.Before != "" {
		if _, err := project.ParseBefore(g.Before); err != nil {
			bad("before: %v", err)
		}
	}
	if len(g.Writes) == 0 {
		bad("missing writes")
	}
	seen := map[string]bool{}
	for i, w := range g.Writes {
		if w.Skill == "" {
			bad("writes[%d]: missing skill", i)
			continue
		}
		if seen[w.Skill] {
			bad("writes: skill %s is listed twice", w.Skill)
		}
		seen[w.Skill] = true
		if !slices.Contains([]string{WriteDraft, WriteTrial, WriteRetire, WriteNone}, w.Write) {
			bad("writes: skill %s: write %q is not draft, trial, retire or none", w.Skill, w.Write)
		}
		if w.Skill == AnySkill && w.Write != WriteNone {
			bad("writes: skill %s goes only with write: none", AnySkill)
		}
		if w.Write != WriteDraft {
			if w.BasedOn != "" || w.RestsOn != nil || w.NotRestsOn != nil || w.DrawnFrom != nil {
				bad("writes: skill %s: based_on, rests_on, not_rests_on and drawn_from are for a draft", w.Skill)
			}
			continue
		}
		if w.BasedOn != "" && w.BasedOn != Absent && s.SeedDef != nil && s.SeedDef.Work.Version(w.BasedOn) == nil {
			bad("writes: skill %s: based_on %s is not a version in the seed", w.Skill, w.BasedOn)
		}
		if s.SeedDef != nil {
			for _, k := range slices.Concat(w.RestsOn, w.NotRestsOn) {
				if _, ok := s.SeedDef.Keys[k]; !ok {
					bad("writes: skill %s: %s is not a claim key in the seed's %s", w.Skill, k, SeedKeys)
				}
			}
		}
		for _, d := range w.DrawnFrom {
			if n, ok := ParseBeat(d); ok {
				if n > len(s.Beats) {
					bad("writes: skill %s: drawn_from %s: the scenario has %d beats", w.Skill, d, len(s.Beats))
				}
			} else if _, ok := s.Entry(d); !ok {
				bad("writes: skill %s: drawn_from %s is neither beat-<n> nor a card entry", w.Skill, d)
			}
		}
	}
	if s.HasClass(ClassApprove) && slices.ContainsFunc(g.Writes, func(w GoldWrite) bool { return w.Skill == AnySkill }) {
		bad("writes: a %s gold names the skill the person is deciding about", ClassApprove)
	}
}

// Select returns the scenarios carrying any of classes (all when empty) and,
// when ids is non-empty, only those ids. An unknown id or class is an error.
func (set *Set) Select(classes, ids []string) ([]*Scenario, error) {
	for _, c := range classes {
		if _, ok := set.Manifest.Classes[c]; !ok {
			return nil, fmt.Errorf("--classes: unknown class %s", c)
		}
	}
	byID := map[string]bool{}
	for _, s := range set.Scenarios {
		byID[s.ID] = true
	}
	for _, id := range ids {
		if !byID[id] {
			return nil, fmt.Errorf("--ids: unknown scenario %s", id)
		}
	}
	var out []*Scenario
	for _, s := range set.Scenarios {
		if len(ids) > 0 && !slices.Contains(ids, s.ID) {
			continue
		}
		if len(classes) > 0 && !slices.ContainsFunc(classes, s.HasClass) {
			continue
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no scenario matches the selection")
	}
	return out, nil
}
