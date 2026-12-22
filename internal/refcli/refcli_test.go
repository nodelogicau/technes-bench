package refcli_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nodelogicau/technes-bench/internal/refcli"
	"github.com/nodelogicau/technes-bench/internal/scenario"
	"github.com/nodelogicau/technes-bench/internal/testutil"
)

func TestMatches(t *testing.T) {
	const commit = "e0b5a05e88838c345cd3f0f5dd2f024ae1553901"
	for build, want := range map[string]bool{
		commit: true, "v0.4.1-0.20261221230626-e0b5a05e8883": true, "v0.4.1-0.20261221230626-e0b5a05e8883+dirty": false,
		"v0.4.0": false, "dev": false,
	} {
		if refcli.Matches(build, commit) != want {
			t.Errorf("build %s against a commit: %v", build, !want)
		}
	}
	if !refcli.Matches("v0.26.0", "v0.26.0") || refcli.Matches("v0.26.1", "v0.26.0") {
		t.Error("a release matches itself alone")
	}
}

func TestSetPasses(t *testing.T) {
	c := testutil.Reference(t)
	set := testutil.Set(t)
	got, err := c.Builds()
	if err != nil {
		t.Fatal(err)
	}
	if err := refcli.CheckPins(got, set.Manifest.Reference); err != nil {
		t.Error(err)
	}
	if err := c.Check(set.Scenarios); err != nil {
		t.Error(err)
	}
}

func TestCheckNamesTheFinding(t *testing.T) {
	c := testutil.Reference(t)
	root := testutil.CopySet(t)
	testutil.Edit(t, filepath.Join(root, "seeds/image/technes/skills/write-reports-dockerfile/v1/write-reports-dockerfile/SKILL.md"), "Alpine", "alpine")
	set, err := scenario.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sel, err := set.Select(nil, []string{"use-sound-image-01"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Check(sel); err == nil || !strings.Contains(err.Error(), "seed seeds/image: technes: ") {
		t.Errorf("a changed version passed: %v", err)
	}
}

func TestRead(t *testing.T) {
	c := testutil.Reference(t)
	seed := testutil.Scenario(t, "use-trial-image-01").SeedDef
	vs, err := c.Read(seed.Technes(), seed.Claims())
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 2 || vs[1].Short() != "write-reports-dockerfile/v2" || vs[1].Standing != "trial" || len(vs[1].Reasons) != 2 || len(vs[1].History.Acts) != 2 || vs[1].History.Acts[0].By.Harness != "claude-code" {
		t.Errorf("read %+v", vs)
	}
}
