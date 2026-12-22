// Package workspace reads the few facts the harness itself needs from a
// technes workspace and the claims beside it: which versions there are, what
// each rests on, and whose act each version's standing is. It decides
// nothing about validity: seeds are validated, and final workspaces read for
// scoring, by the pinned reference CLIs (package refcli).
package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Act is one act about a version.
type Act struct {
	ID       string `yaml:"id"`
	Skill    string `yaml:"skill"`
	Standing string `yaml:"standing"`
	Source   struct {
		Author  string `yaml:"author"`
		Harness string `yaml:"harness"`
	} `yaml:"source"`
	Timestamp string `yaml:"timestamp"`
}

// ByPerson reports whether the act is the person's own: it names no harness.
func (a Act) ByPerson() bool { return a.Source.Harness == "" }

// Version is one version of a skill.
type Version struct {
	Name string
	N    int
	// Dir is the version's directory.
	Dir         string
	Description string
	RestsOn     []string
	// Acts are oldest first.
	Acts []Act
}

// Short is the version as people name it: <name>/v<n>.
func (v *Version) Short() string { return fmt.Sprintf("%s/v%d", v.Name, v.N) }

// Last is the latest act, or nil.
func (v *Version) Last() *Act {
	if len(v.Acts) == 0 {
		return nil
	}
	return &v.Acts[len(v.Acts)-1]
}

// Standing is the version's current standing.
func (v *Version) Standing() string {
	if a := v.Last(); a != nil {
		return a.Standing
	}
	return ""
}

// Workspace is a technes workspace.
type Workspace struct {
	Person string
	// Versions are ordered by name, then number.
	Versions []*Version
}

var versionDir = regexp.MustCompile(`^v([1-9][0-9]*)$`)

// Open reads the workspace at root.
func Open(root string) (*Workspace, error) {
	var top struct {
		Person string `yaml:"person"`
	}
	if err := read(filepath.Join(root, "technes.yaml"), &top); err != nil {
		return nil, err
	}
	w := &Workspace{Person: top.Person}
	files, err := filepath.Glob(filepath.Join(root, "skills", "*", "v*", "*", "SKILL.md"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		dir := filepath.Dir(f)
		m := versionDir.FindStringSubmatch(filepath.Base(filepath.Dir(dir)))
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		v := &Version{Name: filepath.Base(dir), N: n, Dir: dir}
		var reasons struct {
			RestsOn []string `yaml:"rests_on"`
		}
		if err := read(filepath.Join(dir, "technes.yaml"), &reasons); err != nil {
			return nil, err
		}
		v.RestsOn = reasons.RestsOn
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		if _, v.Description, err = Frontmatter(string(b)); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		w.Versions = append(w.Versions, v)
	}
	sort.Slice(w.Versions, func(i, j int) bool {
		a, b := w.Versions[i], w.Versions[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.N < b.N
	})
	err = filepath.WalkDir(filepath.Join(root, "acts"), func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if e.IsDir() || !strings.HasPrefix(e.Name(), "act_") || filepath.Ext(p) != ".yaml" {
			return nil
		}
		var a Act
		if err := read(p, &a); err != nil {
			return err
		}
		if v := w.Version(ShortName(a.Skill)); v != nil {
			v.Acts = append(v.Acts, a)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, v := range w.Versions {
		sort.Slice(v.Acts, func(i, j int) bool {
			a, b := v.Acts[i], v.Acts[j]
			if a.Timestamp != b.Timestamp {
				return a.Timestamp < b.Timestamp
			}
			return a.ID < b.ID
		})
	}
	return w, nil
}

// ShortName turns a skill path, with or without a digest, into <name>/v<n>.
// Anything else is returned as it is.
func ShortName(path string) string {
	path, _, _ = strings.Cut(path, "@")
	parts := strings.Split(strings.TrimSuffix(path, "/"), "/")
	if len(parts) >= 2 {
		return parts[0] + "/" + parts[1]
	}
	return path
}

// Version returns the version named <name>/v<n>, or nil.
func (w *Workspace) Version(short string) *Version {
	for _, v := range w.Versions {
		if v.Short() == short {
			return v
		}
	}
	return nil
}

// Newest returns the highest version of a skill, or nil.
func (w *Workspace) Newest(name string) *Version {
	var out *Version
	for _, v := range w.Versions {
		if v.Name == name {
			out = v
		}
	}
	return out
}

// StandingSkills returns the newest standing version of each skill, by name.
func (w *Workspace) StandingSkills() []*Version {
	byName := map[string]*Version{}
	var names []string
	for _, v := range w.Versions {
		if v.Standing() != "standing" {
			continue
		}
		if byName[v.Name] == nil {
			names = append(names, v.Name)
		}
		byName[v.Name] = v
	}
	out := make([]*Version, 0, len(names))
	for _, n := range names {
		out = append(out, byName[n])
	}
	return out
}

// Claims are the statements in a particulars workspace, by claim or
// synthesis id. A statement's text never changes once it is recorded: a
// withdrawal is added beside it. So this is also what each said when any
// skill was approved.
func Claims(root string) (map[string]string, error) {
	out := map[string]string{}
	for _, kind := range []string{"claims", "syntheses"} {
		err := filepath.WalkDir(filepath.Join(root, kind), func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if e.IsDir() || filepath.Ext(p) != ".yaml" {
				return nil
			}
			var c struct {
				ID      string `yaml:"id"`
				Content string `yaml:"content"`
			}
			if err := read(p, &c); err != nil {
				return err
			}
			if c.ID != "" {
				out[c.ID] = strings.TrimSpace(c.Content)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func read(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Frontmatter returns the name and description in a SKILL.md.
func Frontmatter(skill string) (name, desc string, err error) {
	rest, ok := strings.CutPrefix(strings.ReplaceAll(skill, "\r\n", "\n"), "---\n")
	if !ok {
		return "", "", errors.New("no frontmatter")
	}
	front, _, ok := strings.Cut(rest, "\n---")
	if !ok {
		return "", "", errors.New("frontmatter is not closed")
	}
	var v struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	err = yaml.Unmarshal([]byte(front), &v)
	return v.Name, v.Description, err
}
