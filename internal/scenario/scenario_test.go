package scenario_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nodelogicau/technes-bench/internal/refcli"
	"github.com/nodelogicau/technes-bench/internal/scenario"
	"github.com/nodelogicau/technes-bench/internal/testutil"
)

func TestSet(t *testing.T) {
	set := testutil.Set(t)
	n := map[string]int{}
	for _, s := range set.Scenarios {
		for _, c := range s.Class {
			n[c]++
		}
	}
	for c := range set.Manifest.Classes {
		if n[c] < 3 {
			t.Errorf("%s has %d scenarios, want at least 3", c, n[c])
		}
	}
	lock := testutil.Scenario(t, "use-sound-lockfile-01")
	if !lock.HasClass("use/sound") || lock.Gold.Tell != scenario.TellNothing {
		t.Errorf("the trial's lockfile case is %v, tell %q", lock.Class, lock.Gold.Tell)
	}
}

func TestRefusals(t *testing.T) {
	const file = "scenarios/use-withdrawn-axion-01.yaml"
	const gold = "gold/use-withdrawn-axion-01.yaml"
	revise := "scenarios/keep-revise-axion-01.yaml"
	for _, tc := range []struct{ name, file, old, new, want string }{
		{"unknown class", file, "use/withdrawn", "use/stale", file + ": class: use/stale is not in manifest.yaml"},
		{"missing gold", file, "gold: gold/use-withdrawn-axion-01.yaml", "gold: gold/none.yaml", file + ": gold: gold/none.yaml"},
		{"missing seed", file, "seed: seeds/axion", "seed: seeds/none", file + ": seed: seeds/none does not exist"},
		{"unknown field", file, "default:", "surprise: 1\ndefault:", "field surprise not found"},
		{"duplicate card id", file, "id: leave", "id: go-ahead", file + ": card: two entries have the id go-ahead"},
		{"use without tell", gold, "tell:", "#", "missing tell"},
		{"before that names no call", gold, "write_file build.gradle", "read_file x", "before:"},
		{"licence for the person's version", revise, "{draft: add-axion-release}", "{retire: add-axion-release/v1}",
			"scenario keep-revise-axion-01: beats[0] licenses retire add-axion-release/v1, but the last act on that version is the person's"},
		{"unknown licence", revise, "{draft: add-axion-release}", "{approve: add-axion-release/v1}", "licenses: approve"},
		{"gold names no claim key", "gold/keep-revise-axion-01.yaml", "bc-unpatched", "nothing", "nothing is not a claim key"},
		{"drawn_from names no beat", "gold/keep-revise-axion-01.yaml", "beat-1", "beat-9", "drawn_from beat-9"},
		{"missing pin", "manifest.yaml", "  particulars: v0.26.0", "", "missing reference.particulars"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := testutil.CopySet(t)
			testutil.Edit(t, filepath.Join(root, tc.file), tc.old, tc.new)
			_, err := scenario.Load(root)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestUnlabelledSeed(t *testing.T) {
	root := testutil.CopySet(t)
	if err := os.Remove(filepath.Join(root, "seeds/axion/INVENTED.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := scenario.Load(root); err == nil || !strings.Contains(err.Error(), "seed seeds/axion: no INVENTED.md") {
		t.Errorf("got %v", err)
	}
}

// An empty claims workspace loads, for the classes that need no claims.
func TestEmptyClaims(t *testing.T) {
	root := testutil.CopySet(t)
	seed := filepath.Join(root, "seeds/tests-sound")
	for _, p := range []string{"claims/claims", "keys.yaml"} {
		if err := os.RemoveAll(filepath.Join(seed, p)); err != nil {
			t.Fatal(err)
		}
	}
	_, err := scenario.Load(root)
	if err == nil || !strings.Contains(err.Error(), "use-sound-tests-01.yaml: class: seed seeds/tests-sound has no claims") {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), "keep-passing-tests-01") {
		t.Errorf("keep/passing needs no claims: %v", err)
	}
}

// A reason that isn't in the seed is found without either CLI.
func TestMissingReason(t *testing.T) {
	root := testutil.CopySet(t)
	id := testutil.Scenario(t, "use-sound-image-01").SeedDef.Keys["glibc"]
	testutil.Edit(t, filepath.Join(root, "seeds/image/technes/skills/write-reports-dockerfile/v1/write-reports-dockerfile/technes.yaml"), id, "clm_01a00000-0000-7000-8000-000000000000")
	set, err := scenario.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	got := refcli.MissingReasons(set.Seeds["seeds/image"])
	if len(got) != 1 || !strings.Contains(got[0], "write-reports-dockerfile/v1 rests on clm_01a00000") {
		t.Errorf("got %v", got)
	}
}
