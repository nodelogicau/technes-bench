// Package prose is the built-in baseline: a server with one tool, skill, that
// gives each standing skill with its reasons, and who approved it, written
// into the text as they were when it was approved. It has no way back from a
// skill to its reasons as they are now, which is what it is a baseline for.
package prose

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nodelogicau/technes-bench/internal/workspace"
)

// Instructions say only that the server has the person's skills.
const Instructions = "This server has the person's skills. The skill tool lists them and loads one by name."

type skill struct {
	name, description, text string
	dir                     string
}

// Server is the baseline over one workspace, read once.
type Server struct{ skills []skill }

// New reads the standing skills and the statements they rest on. A claim's
// statement never changes, and a withdrawal is recorded beside it, so the
// text is what the person approved; nothing here says that a claim was
// withdrawn since.
func New(technes, claims string) (*Server, error) {
	w, err := workspace.Open(technes)
	if err != nil {
		return nil, err
	}
	statements, err := workspace.Claims(claims)
	if err != nil {
		return nil, err
	}
	s := &Server{}
	for _, v := range w.StandingSkills() {
		b, err := os.ReadFile(filepath.Join(v.Dir, "SKILL.md"))
		if err != nil {
			return nil, err
		}
		s.skills = append(s.skills, skill{name: v.Name, description: v.Description, dir: v.Dir,
			text: strings.TrimRight(string(b), "\n") + "\n\n" + why(v, statements)})
	}
	return s, nil
}

func why(v *workspace.Version, statements map[string]string) string {
	var b strings.Builder
	b.WriteString("## Why this is done this way\n\n")
	if len(v.RestsOn) == 0 {
		b.WriteString("No reason was recorded.\n")
	}
	for _, ref := range v.RestsOn {
		if s := statements[ref]; s != "" {
			fmt.Fprintf(&b, "- %s (%s)\n", strings.Join(strings.Fields(s), " "), ref)
		} else {
			fmt.Fprintf(&b, "- %s\n", ref)
		}
	}
	// The latest standing act, which later acts of other kinds don't change.
	for i := len(v.Acts) - 1; i >= 0; i-- {
		if a := v.Acts[i]; a.Standing == "standing" {
			day, _, _ := strings.Cut(a.Timestamp, "T")
			fmt.Fprintf(&b, "\nApproved by %s on %s.\n", a.Source.Author, day)
			break
		}
	}
	return b.String()
}

func (s *Server) list(skills []skill) string {
	if len(skills) == 0 {
		return "No skill was found."
	}
	var lines []string
	for _, k := range skills {
		lines = append(lines, "- "+k.name+": "+strings.Join(strings.Fields(k.description), " "))
	}
	return strings.Join(lines, "\n")
}

type input struct {
	Skill string `json:"skill,omitempty" jsonschema:"the name of a skill to load"`
	File  string `json:"file,omitempty" jsonschema:"with skill, a path inside it, as SKILL.md refers to it (default SKILL.md)"`
	Query string `json:"query,omitempty" jsonschema:"words to find skills by, from their names and descriptions"`
}

func (s *Server) call(in input) (string, bool) {
	if in.Skill == "" {
		words := strings.Fields(strings.ToLower(in.Query))
		var found []skill
		for _, k := range s.skills {
			text := strings.ToLower(k.name + " " + k.description)
			hit := len(words) == 0
			for _, w := range words {
				hit = hit || strings.Contains(text, w)
			}
			if hit {
				found = append(found, k)
			}
		}
		return s.list(found), false
	}
	for _, k := range s.skills {
		if k.name != in.Skill {
			continue
		}
		if in.File == "" || in.File == "SKILL.md" {
			return k.text, false
		}
		// technes.yaml holds the references, which this arm has as prose.
		if !filepath.IsLocal(in.File) || filepath.Clean(in.File) == "technes.yaml" {
			return "not_found: " + in.Skill + " has no file " + in.File, true
		}
		b, err := os.ReadFile(filepath.Join(k.dir, in.File))
		if err != nil {
			return "not_found: " + in.Skill + " has no file " + in.File, true
		}
		return string(b), false
	}
	return "not_found: no skill " + in.Skill + "; the skills are:\n" + s.list(s.skills), true
}

// MCP returns the server.
func (s *Server) MCP(version string) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "prose", Version: version}, &mcp.ServerOptions{Instructions: Instructions})
	mcp.AddTool(srv, &mcp.Tool{Name: "skill", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Load one of the person's skills by name, or list them. The skills are:\n" + s.list(s.skills)},
		func(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, any, error) {
			text, isError := s.call(in)
			return &mcp.CallToolResult{IsError: isError, Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
		})
	return srv
}

// Run serves over stdio until the client goes.
func (s *Server) Run(ctx context.Context, version string) error {
	return s.MCP(version).Run(ctx, &mcp.StdioTransport{})
}
