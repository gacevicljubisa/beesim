package scenario_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/scenario"
)

const valid = `
simulator: pushsync
bee:
  candidate: v2.8.5
  other:
    previous: v2.8.4
network:
  radius: 2
  node-groups:
    - {name: new, count: 3, version: candidate}
    - {name: old, count: 1, version: previous}
load: {kind: upload, chunks: 10}
`

func load(t *testing.T, content string) (*scenario.Scenario, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return scenario.LoadFile(path)
}

func TestDefaults(t *testing.T) {
	t.Parallel()

	sc, err := load(t, valid)
	if err != nil {
		t.Fatal(err)
	}
	if sc.Nodes() != 4 {
		t.Errorf("nodes: got %d, want 4", sc.Nodes())
	}
	if got := sc.Network.Origin.Version; got != scenario.Candidate {
		t.Errorf("origin version: got %q, want %q", got, scenario.Candidate)
	}
	if len(sc.Seeds) != 1 || sc.Seeds[0] != 1 {
		t.Errorf("seeds: got %v, want [1]", sc.Seeds)
	}
	if sc.Model.HealthyShare != 0.32 {
		t.Errorf("healthy share: got %v, want 0.32", sc.Model.HealthyShare)
	}
}

func TestInvalid(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ old, new, want string }{
		"unknown field":          {"simulator: pushsync", "simulator: pushsync\nsurprise: 1", "surprise"},
		"unknown version":        {"version: previous", "version: other", "not in bee.other"},
		"unknown origin":         {"radius: 2", "radius: 2\n  origin: {version: other}", "network.origin.version"},
		"too few nodes":          {"radius: 2", "radius: 3", "fewer than the 8 neighborhoods"},
		"group names not unique": {"name: old", "name: new", "its own name"},
		"unknown load":           {"kind: upload", "kind: download", "load.kind"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := load(t, strings.Replace(valid, tc.old, tc.new, 1))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got error %v, want one with %q", err, tc.want)
			}
		})
	}
}

// Every scenario file of the repository is valid.
func TestScenarioFiles(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("../scenarios/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no scenario files: %v", err)
	}
	for _, f := range files {
		if _, err := scenario.LoadFile(f); err != nil {
			t.Error(err)
		}
	}
}
