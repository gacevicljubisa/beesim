package pushsync

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/result"
)

// The scenarios of the setup tests have 600 nodes and 1,500 chunks. These are
// the node groups and the origins that they combine.
const (
	plainNodes = `
    - {name: all, count: 600, version: candidate}`
	mixedNodes = `
    - {name: normal, count: 420, version: candidate}
    - {name: doubled, count: 100, version: candidate, radius: 5}
    - {name: slow, count: 40, version: candidate, extra-latency: 200ms}
    - {name: unreachable, count: 25, version: candidate, reachable: false}
    - {name: not-public, count: 15, version: candidate, public: false}`
	faultyNodes = `
    - {name: normal, count: 480, version: candidate}
    - {name: starting, count: 40, version: candidate, fault: {kind: warmup, until: 5s}}
    - {name: alone, count: 40, version: candidate, fault: {kind: no-peers, until: 5s}}
    - {name: few-peers, count: 40, version: candidate, fault: {kind: missing-peers, missing-share: 0.5}}`

	plainOrigin    = "{}"
	fullNodeOrigin = "{full-node: true, overlay-prefix: ab, missing-peers-share: 0.3, outage: {from: 1s, until: 4s}}"
)

// plainSetup is the setup of the scenario with plainNodes and plainOrigin.
var plainSetup = []result.Field{
	{Name: "full-nodes", Value: "600", MustMatch: true},
	{Name: "radius", Value: "6", MustMatch: true},
	{Name: "load.kind", Value: "upload", MustMatch: true},
	{Name: "load.chunks", Value: "1500", MustMatch: true},
	{Name: "load.proximity-offset", Value: "0"},
	{Name: "network.radius-transition", Value: ""},
	{Name: "nodes.radius", Value: "600 x 6"},
	{Name: "nodes.reachable", Value: "600 x yes"},
	{Name: "nodes.public", Value: "600 x yes"},
	{Name: "nodes.extra-latency", Value: "600 x 0s"},
	{Name: "nodes.stall-share", Value: "600 x 0"},
	{Name: "nodes.fault", Value: "600 x none"},
	{Name: "origin.full-node", Value: "no"},
	{Name: "origin.overlay-prefix", Value: ""},
	{Name: "origin.missing-peers-share", Value: "0"},
	{Name: "origin.outage", Value: ""},
	{Name: "origin.radius-change", Value: ""},
	{Name: "model.credit", Value: "discrete"},
	{Name: "model.credit-threshold", Value: "1.35e+07"},
	{Name: "model.credit-refresh-rate", Value: "4.5e+06"},
	{Name: "model.healthy-share", Value: "0.32"},
	{Name: "model.unhealthy-latency", Value: "0s"},
	{Name: "model.stream-reset-share", Value: "0"},
	{Name: "model.dead-neighborhood-share", Value: "0"},
	{Name: "model.dead-prefix", Value: ""},
	{Name: "stop.network-time", Value: "5m0s"},
	{Name: "stop.same-chunk-same-node", Value: "2000"},
}

func TestSetup(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, nodes, origin string
		changes             map[string]string // the values that are not those of plainSetup
	}{
		{"node settings", mixedNodes, plainOrigin, map[string]string{
			"nodes.radius":        "420 x 6, 100 x 5, 80 x 6",
			"nodes.reachable":     "560 x yes, 25 x no, 15 x yes",
			"nodes.public":        "560 x yes, 40 x no",
			"nodes.extra-latency": "520 x 0s, 40 x 200ms, 40 x 0s",
		}},
		{"node faults", faultyNodes, plainOrigin, map[string]string{
			"nodes.fault": "480 x none, 40 x warmup until 5s, 40 x no-peers until 5s, 40 x missing-peers share 0.5",
		}},
		{"origin settings", plainNodes, fullNodeOrigin, map[string]string{
			"origin.full-node":           "yes",
			"origin.overlay-prefix":      "ab",
			"origin.missing-peers-share": "0.3",
			"origin.outage":              "1s-4s",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			want := slices.Clone(plainSetup)
			for i, f := range want {
				if value, ok := tc.changes[f.Name]; ok {
					want[i].Value = value
				}
			}
			if got := setup(setupConfig(t, tc.nodes, tc.origin)); !slices.Equal(got, want) {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

// The reader of old results files (internal/result/v1.go) and setup write the
// same names and values, so an old run can be compared with a new one. Each
// line is from before format 2 and has only the fields that give a setting.
func TestSetupMatchesOldResults(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, nodes, origin, line string }{
		{"node groups that differ", mixedNodes, plainOrigin, `{"seed":1,"nodes":600,"radius":6,"load":"upload","chunks":1500,
"origin":{"full_node":false},
"groups":[
{"nodes":420,"reachable":true,"public":true,"radius":6},
{"nodes":100,"reachable":true,"public":true,"radius":5},
{"nodes":40,"reachable":true,"public":true,"radius":6},
{"nodes":25,"reachable":false,"public":false,"radius":6},
{"nodes":15,"reachable":true,"public":false,"radius":6}]}`},
		{"full-node origin", plainNodes, fullNodeOrigin, `{"seed":1,"nodes":600,"radius":6,"load":"upload","chunks":1500,
"origin":{"full_node":true},
"groups":[{"nodes":600,"reachable":true,"public":true,"radius":6}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "old.jsonl")
			if err := os.WriteFile(path, []byte(strings.ReplaceAll(tc.line, "\n", "")), 0o644); err != nil {
				t.Fatal(err)
			}
			old, err := result.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(old) != 1 || len(old[0].Setup) == 0 {
				t.Fatalf("got %+v, want one result with a setup", old)
			}
			got := setup(setupConfig(t, tc.nodes, tc.origin))
			for _, want := range old[0].Setup {
				if !slices.Contains(got, want) {
					t.Errorf("no %+v in %+v", want, got)
				}
			}
		})
	}
}

// setupConfig returns the config of a scenario with the node groups and the
// origin.
func setupConfig(t *testing.T, nodes, origin string) Config {
	t.Helper()
	sc, sec, err := loadContent(t, `
simulator: pushsync
bee: {candidate: v2.8.5}
network:
  radius: 6
  node-groups:`+nodes+`
model: {credit: discrete}
pushsync:
  origin: `+origin+`
  load: {kind: upload, chunks: 1500}
  stop: {network-time: 5m, same-chunk-same-node: 2000}
`)
	if err != nil {
		t.Fatal(err)
	}
	return ConfigFromScenario(sc, sec, 1)
}
