// Package testutil holds test doubles shared across packages.
package testutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"

	"github.com/nodelogicau/agentloop/agenttest"
	"github.com/nodelogicau/technes-bench/internal/refcli"
	"github.com/nodelogicau/technes-bench/internal/scenario"
)

// Reply is a scripted assistant turn: text, then tool calls.
type Reply = agenttest.Reply

// ToolUse is one scripted tool call.
type ToolUse = agenttest.ToolUse

// Model is an agent.Provider whose replies come from Script.
type Model = agenttest.Model

// Always is a model that gives one answer.
func Always(text string) *Model {
	return &Model{Script: func(anthropic.MessageNewParams) Reply { return Reply{Text: text} }}
}

// Steps is a model that gives its replies in turn, then "Done.".
func Steps(replies ...Reply) *Model {
	m := &Model{}
	m.Script = func(anthropic.MessageNewParams) Reply {
		if n := len(m.Calls); n <= len(replies) {
			return replies[n-1]
		}
		return Reply{Text: "Done."}
	}
	return m
}

// LastUser returns the text and the tool results of the last user message.
func LastUser(p anthropic.MessageNewParams) (string, []string) {
	var text string
	var results []string
	if len(p.Messages) == 0 {
		return "", nil
	}
	for _, b := range p.Messages[len(p.Messages)-1].Content {
		if b.OfText != nil {
			text += b.OfText.Text
		}
		if b.OfToolResult != nil {
			for _, c := range b.OfToolResult.Content {
				if c.OfText != nil {
					results = append(results, c.OfText.Text)
				}
			}
		}
	}
	return text, results
}

// Root is the repository's root.
func Root(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	for err == nil {
		if _, serr := os.Stat(filepath.Join(dir, "go.mod")); serr == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			break
		}
		dir = filepath.Dir(dir)
	}
	t.Fatal("no go.mod above the test")
	return ""
}

// Set loads the repository's scenario set.
func Set(t *testing.T) *scenario.Set {
	t.Helper()
	set, err := scenario.Load(filepath.Join(Root(t), "scenarios"))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// Scenario returns one scenario of the repository's set.
func Scenario(t *testing.T, id string) *scenario.Scenario {
	t.Helper()
	sel, err := Set(t).Select(nil, []string{id})
	if err != nil {
		t.Fatal(err)
	}
	return sel[0]
}

// Reference returns the pinned reference CLIs, skipping the test when they
// aren't built.
func Reference(t *testing.T) refcli.CLIs {
	t.Helper()
	ref := filepath.Join(Root(t), "dist", "ref")
	c, err := refcli.CLIs{Technes: filepath.Join(ref, "technes"), Particulars: filepath.Join(ref, "particulars")}.Resolve()
	if err != nil {
		t.Skip("the pinned reference CLIs aren't built: run make refs")
	}
	return c
}

// CopySet copies the repository's set somewhere a test can change it.
func CopySet(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "scenarios")
	if err := os.CopyFS(dst, os.DirFS(filepath.Join(Root(t), "scenarios"))); err != nil {
		t.Fatal(err)
	}
	return dst
}

// Edit replaces text in a file, which must have it.
func Edit(t *testing.T, path, old, new string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s does not have %q", path, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}
