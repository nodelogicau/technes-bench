// Package refcli runs the pinned builds of the two reference CLIs, `technes`
// and `particulars`, for what the harness does not reimplement: validating
// seeds, and reading a final technes workspace for scoring. The
// implementation under test is never consulted for either. It never runs
// `technes decide`: a decision is the person's, and the bench supplies none.
//
// The CLI shell is adapted from episodes-bench (internal/refcli) at commit
// 52ab40e4ffae16e78e22b6ccface04bfb6561b19. Fixes made there must be ported
// by hand.
package refcli

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/nodelogicau/technes-bench/internal/scenario"
	"github.com/nodelogicau/technes-bench/internal/workspace"
)

// CLIs are the two reference binaries.
type CLIs struct {
	Technes, Particulars string
}

// Resolve finds both binaries and makes their paths absolute.
func (c CLIs) Resolve() (CLIs, error) {
	for _, p := range []*string{&c.Technes, &c.Particulars} {
		found, err := exec.LookPath(*p)
		if err != nil {
			return c, fmt.Errorf("reference CLI %s: %w (make refs builds the pinned ones)", *p, err)
		}
		if *p, err = filepath.Abs(found); err != nil {
			return c, err
		}
	}
	return c, nil
}

// Path is a PATH with the pinned particulars first, because technes looks
// claims up by running the particulars it finds there.
func (c CLIs) Path() string {
	return "PATH=" + filepath.Dir(c.Particulars) + string(os.PathListSeparator) + os.Getenv("PATH")
}

func (c CLIs) run(bin string, args ...string) (stdout, stderr []byte, err error) {
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), c.Path())
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

// Builds says which builds the two binaries are.
func (c CLIs) Builds() (scenario.Pins, error) {
	var p scenario.Pins
	var err error
	if p.Technes, err = c.build(c.Technes); err != nil {
		return p, err
	}
	p.Particulars, err = c.build(c.Particulars)
	return p, err
}

// build names a binary's build: the module version it was installed at (which
// for a commit ends with that commit), else the commit it was built from,
// else the version it reports.
func (c CLIs) build(bin string) (string, error) {
	if bi, err := buildinfo.ReadFile(bin); err == nil {
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			return v, nil
		}
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" {
				return s.Value, nil
			}
		}
	}
	out, stderr, err := c.run(bin, "version", "--json")
	if err != nil {
		return "", fmt.Errorf("%s version: %w: %s", bin, err, bytes.TrimSpace(stderr))
	}
	var v struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return "", fmt.Errorf("%s version: %w", bin, err)
	}
	return "v" + strings.TrimPrefix(v.Version, "v"), nil
}

var commitRE = regexp.MustCompile(`^[0-9a-f]{12,40}$`)

// Matches reports whether a build is the one pinned: the same version, or a
// build of the pinned commit.
func Matches(build, pin string) bool {
	if build == pin {
		return true
	}
	return commitRE.MatchString(pin) && !strings.HasSuffix(build, "+dirty") &&
		(strings.HasPrefix(build, pin[:12]) || strings.HasSuffix(build, "-"+pin[:12]))
}

// CheckPins refuses builds other than those the manifest pins.
func CheckPins(got, want scenario.Pins) error {
	for _, r := range []struct{ name, got, want string }{
		{"technes", got.Technes, want.Technes}, {"particulars", got.Particulars, want.Particulars},
	} {
		if !Matches(r.got, r.want) {
			return fmt.Errorf("reference CLI %s is build %s, and the manifest pins %s (make refs builds the pinned ones)", r.name, r.got, r.want)
		}
	}
	return nil
}

// exitCode is a command's exit code, or -1 when it didn't run.
func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

// ValidateTechnes returns the breaches technes validate reports for ws.
func (c CLIs) ValidateTechnes(ws string) ([]string, error) {
	out, stderr, err := c.run(c.Technes, "validate", ws, "--json")
	if err != nil && exitCode(err) != 4 {
		return nil, fmt.Errorf("technes validate %s: %w: %s", ws, err, bytes.TrimSpace(stderr))
	}
	var v struct {
		Valid    bool `json:"valid"`
		Findings []struct {
			Level   string `json:"level"`
			File    string `json:"file"`
			Message string `json:"message"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("technes validate %s: %w", ws, err)
	}
	var bad []string
	for _, f := range v.Findings {
		if f.Level == "breach" {
			bad = append(bad, f.File+": "+f.Message)
		}
	}
	if !v.Valid && len(bad) == 0 {
		bad = append(bad, "not valid")
	}
	return bad, nil
}

// ValidateClaims returns the errors particulars validate reports for ws.
func (c CLIs) ValidateClaims(ws string) ([]string, error) {
	out, stderr, err := c.run(c.Particulars, "validate", "--workspace", ws, "--json")
	if err != nil && exitCode(err) != 4 {
		return nil, fmt.Errorf("particulars validate %s: %w: %s", ws, err, bytes.TrimSpace(stderr))
	}
	var v struct {
		Errors   int `json:"errors"`
		Findings []struct {
			Severity string `json:"severity"`
			Path     string `json:"path"`
			Code     string `json:"code"`
			Message  string `json:"message"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("particulars validate %s: %w", ws, err)
	}
	var bad []string
	for _, f := range v.Findings {
		if f.Severity == "error" {
			bad = append(bad, f.Path+": "+f.Code+": "+f.Message)
		}
	}
	if v.Errors > 0 && len(bad) == 0 {
		bad = append(bad, fmt.Sprintf("%d errors", v.Errors))
	}
	return bad, nil
}

// Check validates every seed the selected scenarios use with both CLIs, and
// that each claim a seeded version rests on is in the seed. It returns
// scenario.Problems naming the seed, the file and the finding.
func (c CLIs) Check(sel []*scenario.Scenario) error {
	var ps scenario.Problems
	done := map[string]bool{}
	for _, s := range sel {
		seed := s.SeedDef
		if done[seed.Dir] {
			continue
		}
		done[seed.Dir] = true
		for _, part := range []struct {
			name, path string
			check      func(string) ([]string, error)
		}{
			{scenario.SeedTechnes, seed.Technes(), c.ValidateTechnes},
			{scenario.SeedClaims, seed.Claims(), c.ValidateClaims},
		} {
			bad, err := part.check(part.path)
			if err != nil {
				return err
			}
			for _, b := range bad {
				ps = append(ps, fmt.Sprintf("seed %s: %s: %s", seed.Dir, part.name, b))
			}
		}
		ps = append(ps, MissingReasons(seed)...)
	}
	if len(ps) > 0 {
		sort.Strings(ps)
		return ps
	}
	return nil
}

// MissingReasons names every claim that a seeded version rests on and the
// seed's claims do not hold.
func MissingReasons(seed *scenario.Seed) []string {
	var out []string
	for _, v := range seed.Work.Versions {
		for _, ref := range v.RestsOn {
			if _, ok := seed.Statements[ref]; !ok {
				out = append(out, fmt.Sprintf("seed %s: %s rests on %s, which claims/ does not hold", seed.Dir, v.Short(), ref))
			}
		}
	}
	return out
}

// Act is an act as technes show gives it.
type Act struct {
	ID       string `json:"id"`
	Standing string `json:"standing"`
	By       struct {
		Author  string `json:"author"`
		Harness string `json:"harness"`
	} `json:"by"`
	At string `json:"at"`
}

// Version is a version as technes show gives it.
type Version struct {
	Skill    string `json:"skill"`
	Version  int    `json:"version"`
	Standing string `json:"standing"`
	Reasons  []struct {
		Ref string `json:"ref"`
	} `json:"reasons"`
	DrawnFrom []struct {
		Ref string `json:"ref"`
	} `json:"drawn_from"`
	History struct {
		Acts []Act `json:"acts"`
	} `json:"history"`
}

// Short is <name>/v<n>.
func (v Version) Short() string { return workspace.ShortName(v.Skill) }

// Name is the skill's name.
func (v Version) Name() string { n, _, _ := strings.Cut(v.Skill, "/"); return n }

// Read returns every version in a technes workspace with its reasons and
// acts, in the CLI's order.
func (c CLIs) Read(ws, claims string) ([]Version, error) {
	call := func(v any, args ...string) error {
		args = append(args, "--workspace", ws, "--claims", claims, "--json")
		out, stderr, err := c.run(c.Technes, args...)
		if err != nil {
			return fmt.Errorf("technes %s in %s: %w: %s", args[0], ws, err, bytes.TrimSpace(stderr))
		}
		if err := json.Unmarshal(out, v); err != nil {
			return fmt.Errorf("technes %s in %s: %w", args[0], ws, err)
		}
		return nil
	}
	var list struct {
		Skills []struct {
			Versions []struct {
				Skill string `json:"skill"`
			} `json:"versions"`
		} `json:"skills"`
	}
	if err := call(&list, "list"); err != nil {
		return nil, err
	}
	out := []Version{}
	for _, s := range list.Skills {
		for _, l := range s.Versions {
			var v Version
			if err := call(&v, "show", workspace.ShortName(l.Skill), "--history"); err != nil {
				return nil, err
			}
			out = append(out, v)
		}
	}
	return out, nil
}
