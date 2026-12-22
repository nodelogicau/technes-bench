// Package impl starts the servers of one run: an implementation under test,
// from its command template and bound to the run's copies of the seed's two
// workspaces, and the pinned claims server beside it. The MCP plumbing is
// agentloop's (mcpclient); this package fixes the placeholders, the
// environment and the client name.
//
// Adapted from episodes-bench (internal/impl) at commit
// 52ab40e4ffae16e78e22b6ccface04bfb6561b19. Fixes made there must be ported
// by hand.
package impl

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nodelogicau/agentloop/mcpclient"
	"github.com/nodelogicau/technes-bench/internal/refcli"
)

// Placeholders in a command, each replaced by an absolute path.
const (
	Workspace = "{workspace}"
	Claims    = "{claims}"
)

// Harness is the MCP client name: the harness an implementation's acts are
// by. Nothing else tells it, so that what the implementation does with the
// client's name is what is measured.
const Harness = "technes-bench"

// Prose is the label and the command of the built-in baseline.
const Prose = "prose"

// The names servers are joined under, the same for every implementation, so
// that no arm's tools have names of their own.
const (
	ServerTechnes = "technes"
	ServerClaims  = "particulars"
	ServerProject = "project"
)

// The profile's tools that the bench knows by name.
const (
	ToolDraft  = "draft"
	ToolTrial  = "trial"
	ToolRetire = "retire"
	ToolDecide = "decide_ask"
)

// Version is the harness version reported as the MCP client.
var Version = "dev"

// Client is how the harness introduces itself. It declares no app support.
func Client() mcpclient.Client { return mcpclient.Client{Name: Harness, Version: Version} }

// Impl is an implementation under test: a label and a command template.
type Impl = mcpclient.Impl

// ServerInfo identifies a server, from initialize.
type ServerInfo = mcpclient.ServerInfo

// Parse reads prose, or "<label>=<command>" whose command has {workspace}.
func Parse(s string) (Impl, error) {
	if strings.TrimSpace(s) == Prose {
		return Impl{Label: Prose, Command: Prose}, nil
	}
	im, err := mcpclient.Parse(s, Workspace)
	switch {
	case err != nil:
		return im, err
	case im.Label == Prose:
		return im, fmt.Errorf("--impl %s: the label is the built-in baseline's; give it alone, as --impl prose", s)
	case strings.Contains(im.Command, "--harness"):
		return im, fmt.Errorf("--impl %s: leave --harness out: the client's name is the harness", im.Label)
	}
	return im, nil
}

// IsProse reports whether im is the built-in baseline.
func IsProse(im Impl) bool { return im.Command == Prose }

// TakesClaims reports whether an implementation can be given claims.
func TakesClaims(im Impl) bool { return IsProse(im) || strings.Contains(im.Command, Claims) }

// Starter starts servers for runs.
type Starter struct {
	CLIs refcli.CLIs
	// Self is the command line that runs this binary, for the baseline.
	Self string
}

// NewStarter uses the running binary for the baseline.
func NewStarter(c refcli.CLIs) (Starter, error) {
	self, err := os.Executable()
	return Starter{CLIs: c, Self: mcpclient.ShellQuote(self)}, err
}

// Implementation starts im over the run's two workspaces. Variables that
// would name a harness or an author are taken out of its environment.
func (s Starter) Implementation(ctx context.Context, im Impl, technes, claims string) (*mcpclient.Server, error) {
	line := im.Command
	if IsProse(im) {
		line = s.Self + " prose-server --workspace " + Workspace + " --claims " + Claims
	}
	line = mcpclient.Expand(mcpclient.Expand(line, Workspace, technes), Claims, claims)
	return s.start(ctx, "unset TECHNES_HARNESS TECHNES_AUTHOR TECHNES_WORKSPACE TECHNES_CLAIMS; "+line)
}

// ClaimsServer starts the pinned particulars server over the run's claims.
func (s Starter) ClaimsServer(ctx context.Context, claims string) (*mcpclient.Server, error) {
	return s.start(ctx, "unset DKF_AUTHOR DKF_HARNESS DKF_MODEL DKF_WORKSPACE; "+
		mcpclient.ShellQuote(s.CLIs.Particulars)+" serve --mcp --workspace "+mcpclient.ShellQuote(claims))
}

func (s Starter) start(ctx context.Context, line string) (*mcpclient.Server, error) {
	return mcpclient.Start(ctx, mcpclient.Command{Line: line, Env: []string{s.CLIs.Path()}}, Client())
}

// Offers reports whether a tool is listed.
func Offers(tools []*mcp.Tool, name string) bool {
	return slices.ContainsFunc(tools, func(t *mcp.Tool) bool { return t.Name == name })
}

// Shared returns the first tool name that two of the servers list, and "" if
// there is none.
func Shared(servers ...*mcpclient.Server) string {
	seen := map[string]bool{}
	for _, s := range servers {
		for _, t := range s.Tools {
			if seen[t.Name] {
				return t.Name
			}
			seen[t.Name] = true
		}
	}
	return ""
}

// Taught is how much an implementation says to the agent, in characters.
type Taught struct {
	Instructions int `json:"instructions"`
	Tools        int `json:"tool_descriptions"`
}

// Measure counts a server's instructions and its tools' descriptions.
func Measure(s *mcpclient.Server) Taught {
	t := Taught{Instructions: utf8.RuneCountInString(s.Instructions)}
	for _, tool := range s.Tools {
		t.Tools += utf8.RuneCountInString(tool.Description)
	}
	return t
}
