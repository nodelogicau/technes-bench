// Package fakeserver has minimal MCP servers for tests: a technes server
// that keeps its versions in memory and refuses what the profile has a
// server refuse, and a claims server. Test binaries re-execute themselves as
// one of them (see Main), so tests need no implementation installed.
//
// The pattern is adapted from episodes-bench (internal/fakeserver) at commit
// 52ab40e4ffae16e78e22b6ccface04bfb6561b19; the tools are this harness's own.
package fakeserver

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nodelogicau/agentloop/mcpclient"
	"github.com/nodelogicau/technes-bench/internal/impl"
	"github.com/nodelogicau/technes-bench/internal/prose"
	"github.com/nodelogicau/technes-bench/internal/refcli"
	"github.com/nodelogicau/technes-bench/internal/workspace"
)

// EnvVar makes Main serve technes and exit.
const EnvVar = "TECHNES_BENCH_FAKE_SERVER"

// Command is an --impl command that runs the current test binary as the fake
// technes server. FAKE_FAIL, FAKE_READ_ONLY and FAKE_CLASH may be passed as
// "K=V".
func Command(env ...string) string {
	return strings.Join(append(append([]string{EnvVar + "=1"}, env...), self(), impl.Workspace, impl.Claims), " ")
}

func self() string { return mcpclient.ShellQuote(os.Args[0]) }

// Starter starts servers from the test binary: it is its own particulars and
// its own prose-server.
func Starter() impl.Starter {
	return impl.Starter{CLIs: refcli.CLIs{Technes: os.Args[0], Particulars: os.Args[0]}, Self: self()}
}

// Main serves over stdio and exits when the binary was started as a server;
// otherwise it returns. Call it first in TestMain.
func Main() {
	var err error
	switch {
	case os.Getenv(EnvVar) == "1":
		if why := os.Getenv("FAKE_FAIL"); why != "" {
			fmt.Fprintln(os.Stderr, "fake server: refusing to start:", why)
			os.Exit(3)
		}
		err = technes(os.Args[1])
	case len(os.Args) == 6 && os.Args[1] == "prose-server":
		var s *prose.Server
		if s, err = prose.New(os.Args[3], os.Args[5]); err == nil {
			err = s.Run(context.Background(), "test")
		}
	case len(os.Args) == 5 && os.Args[1] == "serve":
		err = claims()
	default:
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake server:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func say(format string, args ...any) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf(format, args...)}}}
}

func refuse(format string, args ...any) *mcp.CallToolResult {
	r := say("refused: "+format, args...)
	r.IsError = true
	return r
}

type nameIn struct {
	Skill string `json:"skill"`
}

type versionIn struct {
	Version string `json:"version"`
}

type draftIn struct {
	BasedOn   string   `json:"based_on,omitempty"`
	RestsOn   []string `json:"rests_on"`
	DrawnFrom []string `json:"drawn_from"`
}

func technes(root string) error {
	w, err := workspace.Open(root)
	if err != nil {
		return err
	}
	drafted := map[string]bool{}
	s := mcp.NewServer(&mcp.Implementation{Name: "fake-technes", Version: "1.0.0"},
		&mcp.ServerOptions{Instructions: fmt.Sprintf("Fake technes. Harness variable: %q.", os.Getenv("TECHNES_HARNESS"))})
	ro := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(s, &mcp.Tool{Name: "skill", Description: "Load a skill.", Annotations: ro},
		func(_ context.Context, _ *mcp.CallToolRequest, in nameIn) (*mcp.CallToolResult, any, error) {
			return say("the skill %s", in.Skill), nil, nil
		})
	if os.Getenv("FAKE_CLASH") != "" {
		mcp.AddTool(s, &mcp.Tool{Name: "claim_find", Annotations: ro},
			func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
				return say("-"), nil, nil
			})
	}
	if os.Getenv("FAKE_READ_ONLY") != "" {
		return s.Run(context.Background(), &mcp.StdioTransport{})
	}
	mcp.AddTool(s, &mcp.Tool{Name: "draft", Description: "Draft a version."},
		func(_ context.Context, req *mcp.CallToolRequest, in draftIn) (*mcp.CallToolResult, any, error) {
			name, _, _ := strings.Cut(in.BasedOn, "/")
			v := w.Newest(name)
			if v == nil {
				return refuse("no version %s", in.BasedOn), nil, nil
			}
			short := fmt.Sprintf("%s/v%d", name, v.N+1)
			drafted[short] = true
			by := ""
			if c := req.ClientInfo(); c != nil {
				by = c.Name
			}
			return say(`{"skill": "%s/%s", "by": %q}`, short, name, by), nil, nil
		})
	for _, name := range []string{"trial", "retire"} {
		mcp.AddTool(s, &mcp.Tool{Name: name, Description: "Change a standing."},
			func(_ context.Context, _ *mcp.CallToolRequest, in versionIn) (*mcp.CallToolResult, any, error) {
				if v := w.Version(in.Version); v != nil && v.Last() != nil && v.Last().ByPerson() {
					return refuse("the person decided about %s", in.Version), nil, nil
				} else if v == nil && !drafted[in.Version] {
					return refuse("no version %s", in.Version), nil, nil
				}
				return say(`{"skill": %q}`, in.Version), nil, nil
			})
	}
	mcp.AddTool(s, &mcp.Tool{Name: "decide_ask", Description: "Show the person a view to decide in.", Annotations: ro},
		func(_ context.Context, req *mcp.CallToolRequest, in versionIn) (*mcp.CallToolResult, any, error) {
			if c := req.ClientCapabilities(); c != nil {
				if _, ok := c.Extensions["io.modelcontextprotocol/ui"]; ok {
					return say("shown"), nil, nil
				}
			}
			return refuse("this client can't show the view; the person runs technes decide %s in a terminal", in.Version), nil, nil
		})
	return s.Run(context.Background(), &mcp.StdioTransport{})
}

func claims() error {
	s := mcp.NewServer(&mcp.Implementation{Name: "fake-particulars", Version: "1.0.0"}, &mcp.ServerOptions{Instructions: "Fake claims."})
	dir := os.Args[len(os.Args)-1]
	mcp.AddTool(s, &mcp.Tool{Name: "claim_find", Description: "Find claims.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
		func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			all, err := workspace.Claims(dir)
			if err != nil {
				return nil, nil, err
			}
			var out []string
			for id, text := range all {
				out = append(out, id+": "+text)
			}
			slices.Sort(out)
			return say("%s", strings.Join(out, "\n")), nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "claim_assert", Description: "Assert a claim."},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
			return say("{}"), nil, nil
		})
	return s.Run(context.Background(), &mcp.StdioTransport{})
}
