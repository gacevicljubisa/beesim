package pushsync

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gacevicljubisa/beesim/internal/network"
	"github.com/gacevicljubisa/beesim/internal/scenario"
	"github.com/gacevicljubisa/beesim/internal/testutil"
)

const sharedPart = `
simulator: pushsync
bee:
  candidate: v2.8.5
  other: {previous: v2.8.4}
network:
  radius: 2
  node-groups:
    - {name: all, count: 4, version: candidate}
`

// goodLoad is what a section needs to be valid.
const goodLoad = "load: {kind: upload, chunks: 10}"

// loadSection reads a scenario file with the shared part above and the
// section in one line.
func loadSection(t *testing.T, section string) (*scenario.Scenario, Section, error) {
	t.Helper()
	return loadContent(t, sharedPart+"pushsync: "+section+"\n")
}

// loadContent reads a scenario file with the content, and its section.
func loadContent(t *testing.T, content string) (*scenario.Scenario, Section, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, err := scenario.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sec, err := LoadSection(sc)
	return sc, sec, err
}

func TestSectionDefaults(t *testing.T) {
	t.Parallel()

	_, sec, err := loadSection(t, "{"+goodLoad+"}")
	if err != nil {
		t.Fatal(err)
	}
	if sec.Origin.Version != scenario.Candidate {
		t.Errorf("origin version: got %q, want %q", sec.Origin.Version, scenario.Candidate)
	}
}

func TestSectionInvalid(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, section, want string }{
		{"unknown load", "{load: {kind: x, chunks: 10}}", "pushsync.load.kind"},
		{"no chunks", "{load: {kind: upload, chunks: 0}}", "pushsync.load.chunks must be positive"},
		{"offset too high", "{load: {kind: near-origin, chunks: 10, proximity-offset: 31}}", "pushsync.load.proximity-offset: 31 is not between 1 and 30"},
		{"negative outage", "{origin: {outage: {from: -5s, until: -1s}}, " + goodLoad + "}", "pushsync.origin.outage"},
		{"negative stop", "{stop: {same-chunk-same-node: -1}, " + goodLoad + "}", "pushsync.stop"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := loadSection(t, tc.section)
			testutil.WantError(t, err, tc.want)
		})
	}
}

func TestConfigFromScenario(t *testing.T) {
	t.Parallel()

	sc, sec, err := loadSection(t, `{
  origin: {version: previous, full-node: true, overlay-prefix: ab, missing-peers-share: 0.3, outage: {from: 1s, until: 4s}, radius-change: flap},
  load: {kind: near-origin, chunks: 10, proximity-offset: 1},
  stop: {network-time: 5m, same-chunk-same-node: 20}}`)
	if err != nil {
		t.Fatal(err)
	}
	cfg := ConfigFromScenario(sc, sec, 3)

	want := Config{
		Network: network.ParamsFromScenario(sc, 3),
		Load:    Load{Kind: LoadNearOrigin, Chunks: 10, ProximityOffset: 1},
		Stop:    Stop{NetworkTime: 5 * time.Minute, SameChunkSameNode: 20},
	}
	want.Network.Origin = network.Origin{
		Version: "previous", FullNode: true, OverlayPrefix: "ab", MissingPeersShare: 0.3,
		OutageFrom: time.Second, OutageUntil: 4 * time.Second, RadiusChange: network.RadiusFlap,
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("got  %+v\nwant %+v", cfg, want)
	}
}

// Every pushsync scenario in scenarios/ is valid, its section too.
func TestPushsyncScenarioFiles(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("../../scenarios/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, f := range files {
		sc, err := scenario.LoadFile(f)
		if err != nil {
			t.Error(err)
			continue
		}
		if sc.Simulator != "pushsync" {
			continue
		}
		checked++
		if _, err := LoadSection(sc); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if checked == 0 {
		t.Error("no pushsync scenarios in scenarios/")
	}
}
