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

// oldRollout is pushsync-rollout.yaml in the format before the sections.
const oldRollout = `
simulator: pushsync
about: 800 of 1,000 nodes on the candidate, next to v2.8.5 and v2.8.4

bee:
  candidate: master        # or: go run ./cmd/beesim run -candidate <ref or folder> ...
  other:
    v285: v2.8.5
    v284: v2.8.4

network:
  radius: 8
  origin:
    version: v285          # the origin counts the shallow receipts: keep it the same as in the baseline
  node-groups:
    - {name: old, count: 100, version: v284}
    - {name: current, count: 200, version: v285}
    - {name: upgraded, count: 800, version: candidate}

load:
  kind: upload
  chunks: 5000

model:
  credit: discrete

stop:
  network-time: 5m
  same-chunk-same-node: 2000

seeds: [1, 2, 3]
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

func TestSharedPartAndSection(t *testing.T) {
	t.Parallel()

	sc := mustLoad(t, valid)
	if sc.Network.Radius != 2 {
		t.Errorf("radius: got %d, want 2", sc.Network.Radius)
	}
	var sec section
	if err := sc.DecodeSection(&sec); err != nil {
		t.Fatal(err)
	}
	if sec.Size != 10 {
		t.Errorf("size: got %d, want 10", sec.Size)
	}
}

// LoadFile keeps the section and does not look at its fields.
func TestLoadFileKeepsSection(t *testing.T) {
	t.Parallel()

	sc := mustLoad(t, strings.Replace(valid, "{size: 10}", "[not, a, section]", 1))
	if _, ok := sc.Sections["madeup"]; !ok || len(sc.Sections) != 1 {
		t.Errorf("sections: got %v, want madeup only", sc.Sections)
	}
}

func TestMissingSection(t *testing.T) {
	t.Parallel()

	sc := mustLoad(t, strings.Replace(valid, "madeup: {size: 10}", "", 1))
	testutil.WantError(t, sc.DecodeSection(&section{}), `"madeup:" is missing`)
}

func TestSectionIsStrict(t *testing.T) {
	t.Parallel()

	sc := mustLoad(t, strings.Replace(valid, "size: 10", "size: 10, surprise: 1", 1))
	err := sc.DecodeSection(&section{})
	testutil.WantError(t, err, "madeup", "surprise")
	// the section is decoded on its own, so its line numbers are not those of the file
	if strings.Contains(err.Error(), "line ") {
		t.Errorf("the error has a line number: %v", err)
	}
}

func TestOldFormatHint(t *testing.T) {
	t.Parallel()

	pushsync := strings.ReplaceAll(valid, "madeup", "pushsync")
	for _, tc := range []struct{ name, content, want string }{
		{"load", pushsync + "load: {kind: upload, chunks: 10}\n", "move load into"},
		{"stop", pushsync + "stop: {network-time: 5m}\n", "move stop into"},
		{"origin", strings.Replace(pushsync, "radius: 2", "radius: 2\n  origin: {version: previous}", 1), "move network.origin into"},
		{"a whole file", oldRollout, "move network.origin, load, stop into"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := load(t, tc.content)
			testutil.WantError(t, err, "old format", "pushsync:", tc.want)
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
		{"unknown field", "radius: 2", "radius: 2\n  surprise: 1", "surprise"},
		{"unknown version", "version: previous", "version: other", "not in bee.other"},
		{"too few nodes", "radius: 2", "radius: 3", "fewer than the 8 neighborhoods"},
		{"group names not unique", "name: old", "name: new", "its own name"},
		{"unknown fault", "count: 1,", "count: 1, fault: {kind: x},", "fault.kind"},
		{"unknown transition", "radius: 2", "radius: 2\n  radius-transition: x", "network.radius-transition"},
		{"unknown credit", "madeup:", "model: {credit: x}\nmadeup:", "model.credit"},
		{"share above 1", "madeup:", "model: {stream-reset-share: 2}\nmadeup:", "model.stream-reset-share"},
		{"prefix not hex", "madeup:", "model: {dead-prefix: xy}\nmadeup:", "model.dead-prefix"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := load(t, strings.Replace(valid, tc.old, tc.new, 1))
			testutil.WantError(t, err, tc.want)
		})
	}
}

func TestHasVersion(t *testing.T) {
	t.Parallel()

	sc := mustLoad(t, valid)
	for name, want := range map[string]bool{"candidate": true, "previous": true, "other": false, "": false} {
		if got := sc.HasVersion(name); got != want {
			t.Errorf("HasVersion(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestKinds(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		kind interface{ Valid() bool }
		want bool
	}{
		{scenario.CreditOff, true},
		{scenario.CreditDiscrete, true},
		{scenario.CreditContinuous, true},
		{scenario.CreditMode("x"), false},
		{scenario.FaultWarmup, true},
		{scenario.FaultNoPeers, true},
		{scenario.FaultMissingPeers, true},
		{scenario.FaultKind("x"), false},
		{scenario.TransitionEarly, true},
		{scenario.TransitionLate, true},
		{scenario.RadiusTransition("x"), false},
	} {
		if got := tc.kind.Valid(); got != tc.want {
			t.Errorf("%T %q: valid %t, want %t", tc.kind, tc.kind, got, tc.want)
		}
	}
}

func TestEmptyCreditIsOff(t *testing.T) {
	t.Parallel()

	sc := mustLoad(t, valid+"model: {credit: \"\"}\n")
	if sc.Model.Credit != scenario.CreditOff {
		t.Errorf("credit: got %q, want %q", sc.Model.Credit, scenario.CreditOff)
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
