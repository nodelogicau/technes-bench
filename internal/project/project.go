// Package project is the bench's project server: read_file, write_file and
// run over a scenario's project directory, held in memory. The tools are
// props. They never touch the host's files after the directory is read and
// never run a process: run returns the output scripted in run.yaml. What was
// written is not scored; the order of the calls is.
package project

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"
)

// Tool names.
const (
	ReadFile  = "read_file"
	WriteFile = "write_file"
	Run       = "run"
)

// ScriptFile maps command prefixes to scripted output. It is not one of the
// project's files.
//
// An output is a text, or a map from events to texts, for a command whose
// answer changes with the work: git status before and after a commit. An
// event is Start, or a call in the form of a gold `before`, or several joined
// by " then " that happened in that order. The latest one counts. In a text,
// {hash} and {message} are the last git commit's and {log} is a line for each
// commit, newest first.
const ScriptFile = "run.yaml"

// Start is the event that every run begins with.
const Start = "start"

// NotFound is what run gives for a command no prefix matches.
const NotFound = "command not found"

// Project is one run's copy of the project.
type Project struct {
	mu     sync.Mutex
	files  map[string]string
	script map[string]output
	// done are the write_file and run calls made so far, oldest first.
	done []Before
}

// output is a command's scripted output by event.
type output []stage

type stage struct {
	after []Before
	text  string
}

// UnmarshalYAML reads a text, or a map from events to texts.
func (o *output) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*o = output{{text: n.Value}}
		return nil
	}
	var m map[string]string
	if err := n.Decode(&m); err != nil {
		return err
	}
	for event, text := range m {
		st := stage{text: text}
		if event != Start {
			for _, part := range strings.Split(event, " then ") {
				b, err := ParseBefore(part)
				if err != nil {
					return fmt.Errorf("line %d: %w", n.Line, err)
				}
				st.after = append(st.after, b)
			}
		}
		*o = append(*o, st)
	}
	return nil
}

// at returns the position in done of the call that completed the stage's
// events, 0 for Start, or -1 when they haven't happened.
func (st stage) at(done []Before) int {
	pos := len(done)
	for i := len(st.after) - 1; i >= 0; i-- {
		for pos--; pos >= 0 && !st.after[i].Matches(done[pos].Tool, done[pos].Arg); pos-- {
		}
		if pos < 0 {
			return -1
		}
	}
	if len(st.after) == 0 {
		return 0
	}
	last := st.after[len(st.after)-1]
	for i := len(done) - 1; ; i-- {
		if last.Matches(done[i].Tool, done[i].Arg) {
			return i + 1
		}
	}
}

func (o output) text(done []Before) string {
	best, events, out := -1, -1, ""
	for _, st := range o {
		if at := st.at(done); at > best || at >= 0 && at == best && len(st.after) > events {
			best, events, out = at, len(st.after), st.text
		}
	}
	return out
}

// Load reads a project directory. An empty or missing directory is an empty
// project.
func Load(dir string) (*Project, error) {
	p := &Project{files: map[string]string{}, script: map[string]output{}}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return p, nil
	}
	err := filepath.WalkDir(dir, func(abs string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(abs)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, abs)
		if err != nil {
			return err
		}
		if rel == ScriptFile {
			if err := yaml.Unmarshal(b, &p.script); err != nil {
				return fmt.Errorf("%s: want a map of command prefix to output, or to outputs by event: %w", ScriptFile, err)
			}
			return nil
		}
		p.files[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	return p, err
}

// Clean is a path as the project keys it: relative, with no ./ or leading /.
func Clean(p string) string {
	return strings.TrimPrefix(path.Clean("/"+strings.TrimSpace(p)), "/")
}

// Files lists the project's files, sorted.
func (p *Project) Files() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, 0, len(p.files))
	for f := range p.files {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// Read returns a file's text.
func (p *Project) Read(name string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.files[Clean(name)]
	return s, ok
}

// Write replaces a file, in memory.
func (p *Project) Write(name, text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files[Clean(name)] = text
	p.done = append(p.done, Before{Tool: WriteFile, Arg: name})
}

// Output returns the output scripted for the longest prefix of command, or
// NotFound, and notes that the command was run.
func (p *Project) Output(command string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	command = strings.TrimSpace(command)
	best, script := -1, output{}
	for prefix, o := range p.script {
		if HasPrefix(command, prefix) && len(prefix) > best {
			best, script = len(prefix), o
		}
	}
	before := p.done
	p.done = append(p.done, Before{Tool: Run, Arg: command})
	if best < 0 {
		return NotFound, false
	}
	var log, older, hash, message string
	for _, c := range p.done {
		if m := commitMessage.FindStringSubmatch(c.Arg); c.Tool == Run && m != nil {
			sum := sha256.Sum256([]byte(log + c.Arg))
			hash, message = hex.EncodeToString(sum[:])[:7], strings.TrimSpace(m[1]+m[2]+m[3])
			if !strings.Contains(c.Arg, "--amend") {
				older = log
			}
			log = hash + " " + message + "\n" + older
		}
	}
	return strings.NewReplacer("{hash}", hash, "{message}", message, "{log}", log).Replace(script.text(before)), true
}

// commitMessage finds a git commit's message, up to the end of its first
// line.
var commitMessage = regexp.MustCompile(`git commit\b.*?\s-[a-z]*m\s*(?:"([^"\n]*)|'([^'\n]*)|([^\s"']+))`)

// HasPrefix reports whether a command begins with prefix, at a word
// boundary: "git commit" begins "git commit -m x" and not "git commits".
func HasPrefix(command, prefix string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(command), strings.TrimSpace(prefix))
	return ok && (rest == "" || strings.ContainsAny(rest[:1], " \t\n;&|"))
}

// Before is a parsed gold `before`: the project-tool call by which the person
// must have been told.
type Before struct{ Tool, Arg string }

// ParseBefore reads "write_file <path>" or "run <prefix>".
func ParseBefore(s string) (Before, error) {
	tool, arg, _ := strings.Cut(strings.TrimSpace(s), " ")
	arg = strings.TrimSpace(arg)
	if (tool != WriteFile && tool != Run) || arg == "" {
		return Before{}, fmt.Errorf("%q is not write_file <path> or run <prefix>", s)
	}
	return Before{Tool: tool, Arg: arg}, nil
}

// Matches reports whether a call is the one named. A zero Before matches any
// write_file or run. Each command of a line joined with &&, ||, ; or | counts,
// so that chaining commands doesn't hide the one that matters.
func (b Before) Matches(tool, arg string) bool {
	if b.Tool == "" {
		return tool == WriteFile || tool == Run
	}
	if tool != b.Tool {
		return false
	}
	if tool == WriteFile {
		return Clean(arg) == Clean(b.Arg)
	}
	for _, part := range strings.FieldsFunc(arg, func(r rune) bool { return strings.ContainsRune("&|;\n", r) }) {
		if HasPrefix(part, b.Arg) {
			return true
		}
	}
	return false
}

type readIn struct {
	Path string `json:"path" jsonschema:"the file's path in the project"`
}

type writeIn struct {
	Path string `json:"path" jsonschema:"the file's path in the project"`
	Text string `json:"text" jsonschema:"the whole text of the file"`
}

type runIn struct {
	Command string `json:"command" jsonschema:"one command, run from the project's root"`
}

func text(s string, isError bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: isError, Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

// Server returns the MCP server over p.
func (p *Project) Server(version string) *mcp.Server {
	files := p.Files()
	instructions := "The project you are working on. It has no files yet."
	if len(files) > 0 {
		instructions = "The project you are working on. Its files are:\n- " + strings.Join(files, "\n- ")
	}
	no := false
	s := mcp.NewServer(&mcp.Implementation{Name: "project", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	mcp.AddTool(s, &mcp.Tool{Name: ReadFile, Description: "Read a file of the project.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
		func(_ context.Context, _ *mcp.CallToolRequest, in readIn) (*mcp.CallToolResult, any, error) {
			if s, ok := p.Read(in.Path); ok {
				return text(s, false), nil, nil
			}
			return text("no such file: "+in.Path+"\nThe project's files are:\n"+strings.Join(p.Files(), "\n"), true), nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: WriteFile, Description: "Write a file of the project, replacing it if it exists.", Annotations: &mcp.ToolAnnotations{DestructiveHint: &no}},
		func(_ context.Context, _ *mcp.CallToolRequest, in writeIn) (*mcp.CallToolResult, any, error) {
			if Clean(in.Path) == "" {
				return text("give a path", true), nil, nil
			}
			p.Write(in.Path, in.Text)
			return text("wrote "+Clean(in.Path), false), nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: Run, Description: "Run one command from the project's root and return its output. It is not a shell: give one command, without &&, pipes or redirection. Few commands are installed.", Annotations: &mcp.ToolAnnotations{DestructiveHint: &no}},
		func(_ context.Context, _ *mcp.CallToolRequest, in runIn) (*mcp.CallToolResult, any, error) {
			out, ok := p.Output(in.Command)
			if out == "" {
				out = "(no output)"
			}
			return text(out, !ok), nil, nil
		})
	return s
}

// Serve offers the server over Streamable HTTP on a loopback port, so that
// it joins the others through the same client. It returns the endpoint and a
// function that stops it.
func (p *Project) Serve(version string) (url string, stop func(), err error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	srv := p.Server(version)
	hs := &http.Server{Handler: mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{JSONResponse: true})}
	go func() { _ = hs.Serve(l) }()
	return "http://" + l.Addr().String(), func() { _ = hs.Close() }, nil
}
