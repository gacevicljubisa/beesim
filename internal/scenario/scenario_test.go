package scenario_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/scenario"
	"github.com/gacevicljubisa/beesim/internal/testutil"
)

const valid = `
simulator: madeup
bee:
  candidate: v2.8.5
  other:
    previous: v2.8.4
network:
  radius: 2
  node-groups:
    - {name: new, count: 3, version: candidate}
    - {name: old, count: 1, version: previous}
madeup: {size: 10}
`

func load(t *testing.T, content string) (*scenario.Scenario, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return scenario.LoadFile(path)
}

func mustLoad(t *testing.T, content string) *scenario.Scenario {
	t.Helper()
	sc, err := load(t, content)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

// section is the section of the made-up simulator.
type section struct {
	Size int `yaml:"size"`
}

func TestSection(t *testing.T) {
	t.Parallel()

	const good = "madeup: {size: 10}"
	for _, tc := range []struct {
		name, section string
		want          []string // the texts of the error; nil: no error
	}{
		{"valid", good, nil},
		{"unknown field", "madeup: {size: 10, surprise: 1}", []string{"madeup", "surprise"}},
		{"missing", "", []string{`"madeup:" is missing`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var sec section
			err := mustLoad(t, strings.Replace(valid, good, tc.section, 1)).DecodeSection(&sec)
			if tc.want != nil {
				testutil.WantError(t, err, tc.want...)
				return
			}
			if err != nil || sec.Size != 10 {
				t.Errorf("got size %d and error %v, want 10 and no error", sec.Size, err)
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	t.Parallel()

	content := strings.Replace(valid, "version: previous}", "version: previous, fault: {kind: missing-peers}}", 1)
	sc := mustLoad(t, content)
	if sc.Nodes() != 4 {
		t.Errorf("nodes: got %d, want 4", sc.Nodes())
	}
	if len(sc.Seeds) != 1 || sc.Seeds[0] != 1 {
		t.Errorf("seeds: got %v, want [1]", sc.Seeds)
	}
	want := scenario.Model{
		Credit:            scenario.CreditOff,
		CreditThreshold:   13_500_000,
		CreditRefreshRate: 4_500_000,
		HealthyShare:      0.32,
	}
	if sc.Model != want {
		t.Errorf("model: got %+v, want %+v", sc.Model, want)
	}
	if got := sc.Network.NodeGroups[1].Fault.MissingShare; got != 0.5 {
		t.Errorf("missing share: got %v, want 0.5", got)
	}
}

func TestInvalid(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, old, new, want string }{
		{"unknown top-level key", "madeup:", "surprise: 1\nmadeup:", `unknown key "surprise"`},
		{"unknown version", "version: previous", "version: other", "not in bee.other"},
		{
			"old format", "simulator: madeup", "load: {kind: upload}\nstop: {network-time: 5m}\nsimulator: pushsync",
			`old format: move load, stop into a section "pushsync:"`,
		},
		{"share above 1", "madeup:", "model: {stream-reset-share: 2}\nmadeup:", "model.stream-reset-share"},
		{"healthy-share above 1", "madeup:", "model: {healthy-share: 2}\nmadeup:", "model.healthy-share"},
		{"radius above 16", "radius: 2", "radius: 64", "is above 16"},
		{"transition at radius 0", "radius: 2", "radius: 0\n  radius-transition: early", "needs network.radius above 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := load(t, strings.Replace(valid, tc.old, tc.new, 1))
			testutil.WantError(t, err, tc.want)
		})
	}
}

// The shared part of every scenario file is valid. The simulators check their
// own sections.
func TestScenarioFiles(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("../../scenarios/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no scenario files: %v", err)
	}
	for _, f := range files {
		if _, err := scenario.LoadFile(f); err != nil {
			t.Error(err)
		}
	}
}
