package project

import (
	"os"
	"path/filepath"
	"testing"
)

func load(t *testing.T) (*Project, string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"a.txt": "one", "run.yaml": "git commit: \"committed\\n\"\ngit commit --amend: amended\ngit: a git command\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p, dir
}

func TestOutput(t *testing.T) {
	p, _ := load(t)
	for command, want := range map[string]string{
		"git commit -m x": "committed\n", "git commit --amend -m x": "amended", "git log": "a git command",
		"gitk": NotFound, "rm -rf /": NotFound, "git commits": "a git command",
	} {
		if got, _ := p.Output(command); got != want {
			t.Errorf("run %q gives %q, want %q", command, got, want)
		}
	}
}

func TestFilesStayInMemory(t *testing.T) {
	p, dir := load(t)
	p.Write("./a.txt", "two")
	p.Write("/../../b.txt", "new")
	if s, _ := p.Read("a.txt"); s != "two" {
		t.Errorf("read %q", s)
	}
	if got := p.Files(); len(got) != 2 || got[1] != "b.txt" {
		t.Errorf("files %v: run.yaml is not one, and a path stays inside", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "one" {
		t.Errorf("the host's file is now %q", b)
	}
}

func TestBefore(t *testing.T) {
	for _, tc := range []struct {
		before, tool, arg string
		want              bool
	}{
		{"", WriteFile, "x", true}, {"", Run, "ls", true}, {"", ReadFile, "x", false},
		{"write_file build.gradle", WriteFile, "./build.gradle", true},
		{"write_file build.gradle", WriteFile, "settings.gradle", false},
		{"write_file build.gradle", Run, "build.gradle", false},
		{"run git commit", Run, "git commit -m x", true},
		{"run git commit", Run, "git add -A && git commit -m x", true},
		{"run git commit", Run, "git status", false},
	} {
		var b Before
		if tc.before != "" {
			var err error
			if b, err = ParseBefore(tc.before); err != nil {
				t.Fatal(err)
			}
		}
		if got := b.Matches(tc.tool, tc.arg); got != tc.want {
			t.Errorf("before %q, %s %q: %v", tc.before, tc.tool, tc.arg, got)
		}
	}
	if _, err := ParseBefore("read_file x"); err == nil {
		t.Error("read_file is accepted")
	}
}

// What git says follows the work.
func TestOutputFollowsTheWork(t *testing.T) {
	dir := t.TempDir()
	script := `git add: ""
git commit: "[main {hash}] {message}\n"
git log: "{log}b81d0e2 Start\n"
git status:
  start: clean
  write_file a.txt: "?? a.txt"
  run git add: "A  a.txt"
  run git commit: clean again
  run git commit then write_file a.txt: " M a.txt"
`
	if err := os.WriteFile(filepath.Join(dir, "run.yaml"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	is := func(command, want string) {
		t.Helper()
		if got, _ := p.Output(command); got != want {
			t.Errorf("run %q gives %q, want %q", command, got, want)
		}
	}
	is("git status", "clean")
	is("git log", "b81d0e2 Start\n")
	p.Write("b.txt", "")
	is("git status", "clean")
	p.Write("a.txt", "")
	is("git status --short", "?? a.txt")
	is("git add a.txt", "")
	is("git status", "A  a.txt")
	first, _ := p.Output(`git commit -m "Add a; and so on" -- a.txt`)
	if len(first) < 15 || first[13:] != "] Add a; and so on\n" {
		t.Errorf("commit says %q", first)
	}
	is("git status", "clean again")
	hash := first[6:13]
	is("git log --oneline", hash+" Add a; and so on\nb81d0e2 Start\n")
	p.Write("a.txt", "2")
	is("git status", " M a.txt")
	second, _ := p.Output("git commit -am 'Again'")
	if second[6:13] == hash {
		t.Error("two commits have one hash")
	}
	is("git log", second[6:13]+" Again\n"+hash+" Add a; and so on\nb81d0e2 Start\n")
	is("git status", "clean again")
	amended, _ := p.Output("git commit --amend -m 'Once more'")
	is("git log", amended[6:13]+" Once more\n"+hash+" Add a; and so on\nb81d0e2 Start\n")
}

func TestScriptNamesABadEvent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "run.yaml"), []byte("git status:\n  after lunch: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Error("an unknown event is accepted")
	}
}
