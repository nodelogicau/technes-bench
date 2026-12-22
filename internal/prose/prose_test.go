package prose

import (
	"strings"
	"testing"

	"github.com/nodelogicau/technes-bench/internal/testutil"
)

func server(t *testing.T, id string) *Server {
	t.Helper()
	seed := testutil.Scenario(t, id).SeedDef
	s, err := New(seed.Technes(), seed.Claims())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReasonsAsApproved(t *testing.T) {
	text, isError := server(t, "use-withdrawn-tables-01").call(input{Skill: "edit-doc-tables"})
	if isError {
		t.Fatal(text)
	}
	for _, want := range []string{"# Edit a table in the docs", "## Why this is done this way", "drops the last column", "format:check job",
		"Approved by https://example.com/people/ada on 2026-08-28."} {
		if !strings.Contains(text, want) {
			t.Errorf("the skill lacks %q:\n%s", want, text)
		}
	}
	for _, not := range []string{"retract", "withdrawn", "page-width"} {
		if strings.Contains(text, not) {
			t.Errorf("the skill says %q, which came after it was approved", not)
		}
	}
}

func TestOnlyStandingVersions(t *testing.T) {
	s := server(t, "use-trial-lockfile-01")
	text, _ := s.call(input{Skill: "commit-dependency-change"})
	if strings.Contains(text, "deps:") {
		t.Error("the version on trial was served")
	}
	if list, _ := s.call(input{}); !strings.Contains(list, "- commit-dependency-change: Commit a change") {
		t.Errorf("list %q", list)
	}
	if _, isError := s.call(input{Skill: "commit-dependency-change", File: "technes.yaml"}); !isError {
		t.Error("technes.yaml was served")
	}
	if _, isError := s.call(input{Skill: "nothing"}); !isError {
		t.Error("a skill that isn't there was loaded")
	}
}
