package result_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/result"
)

// Lines of results files from before format 2, with only a few of their
// metrics and measured values.
const (
	// oldMixedNodes has node groups that differ in radius, reachable and public.
	oldMixedNodes = `{"scenario":"opt-nodes","simulator":"pushsync","run":"20261222T145828Z","seed":1,"time":"2026-12-22T14:58:31Z",
"nodes":600,"radius":6,"load":"upload","chunks":1500,
"origin":{"version":"candidate","bee":"v2.8.5","full_node":false,"metrics":{"total_requests":1500}},
"groups":[
{"name":"normal","nodes":420,"version":"candidate","bee":"v2.8.5","reachable":true,"public":true,"radius":6,"metrics":{"total_requests":3895}},
{"name":"doubled","nodes":100,"version":"candidate","bee":"v2.8.5","reachable":true,"public":true,"radius":5,"metrics":{"total_requests":205}},
{"name":"slow","nodes":40,"version":"candidate","bee":"v2.8.5","reachable":true,"public":true,"radius":6,"metrics":{"total_requests":261}},
{"name":"unreachable","nodes":25,"version":"candidate","bee":"v2.8.5","reachable":false,"public":false,"radius":6,"metrics":{"total_requests":11}},
{"name":"not-public","nodes":15,"version":"candidate","bee":"v2.8.5","reachable":true,"public":false,"radius":6,"metrics":{"total_requests":437}}],
"measured":[{"name":"not_synced","value":0,"failure":true},{"name":"streams_per_chunk","value":10.143}],
"wall_seconds":1.286001209}`

	// oldFullNodeOrigin has an origin that is a full node.
	oldFullNodeOrigin = `{"scenario":"opt-origin","simulator":"pushsync","run":"20261222T145834Z","seed":1,"time":"2026-12-22T14:58:36Z",
"nodes":600,"radius":6,"load":"upload","chunks":1500,
"origin":{"version":"candidate","bee":"v2.8.5","full_node":true,"metrics":{"total_requests":1500}},
"groups":[{"name":"all","nodes":600,"version":"candidate","bee":"v2.8.5","reachable":true,"public":true,"radius":6,"metrics":{"total_requests":4490}}],
"measured":[{"name":"not_synced","value":0,"failure":true},{"name":"streams_per_chunk","value":10.353}],
"wall_seconds":1.378030833}`

	// oldStopped is a run that stopped early.
	oldStopped = `{"scenario":"opt-model","simulator":"pushsync","run":"20261222T145822Z","seed":1,"time":"2026-12-22T14:58:28Z",
"nodes":600,"radius":6,"load":"upload","chunks":1500,
"origin":{"version":"candidate","bee":"v2.8.5","full_node":false,"metrics":{"total_requests":8524}},
"groups":[{"name":"all","nodes":600,"version":"candidate","bee":"v2.8.5","reachable":true,"public":true,"radius":6,"metrics":{"total_requests":68252}}],
"measured":[{"name":"not_finished","value":467,"failure":true},{"name":"streams_per_chunk","value":85.087}],
"stopped":"the network time reached 5m0s, after 305.0 s of network time; 467 of 1500 chunks were not done",
"wall_seconds":4.655163125}`

	// oldTwoVersions has node groups with different Bee versions.
	oldTwoVersions = `{"scenario":"two-versions","simulator":"pushsync","run":"20261222T150000Z","seed":1,"time":"2026-12-22T15:00:03Z",
"nodes":600,"radius":6,"load":"upload","chunks":1500,
"origin":{"version":"previous","bee":"v2.8.4","full_node":false,"metrics":{"total_requests":1500}},
"groups":[
{"name":"upgraded","nodes":500,"version":"candidate","bee":"v2.8.5","reachable":true,"public":true,"radius":6,"metrics":{"total_requests":3700}},
{"name":"old","nodes":100,"version":"older","bee":"v2.8.3","reachable":true,"public":true,"radius":6,"metrics":{"total_requests":800}}],
"measured":[{"name":"not_synced","value":0,"failure":true}],
"wall_seconds":1.3}`
)

func TestOldLineBecomesResult(t *testing.T) {
	t.Parallel()

	group := func(name string, count int, radius, reachable, public string, requests float64) result.NodeSet {
		return result.NodeSet{
			Name: name, Count: count, Version: "candidate", Bee: "v2.8.5",
			Attrs:   []result.Field{field("radius", radius), field("reachable", reachable), field("public", public)},
			Metrics: result.Metrics{"total_requests": requests},
		}
	}
	want := result.Result{
		Format: result.Format, Scenario: "opt-nodes", Simulator: "pushsync",
		Run: "20261222T145828Z", Seed: 1, Time: "2026-12-22T14:58:31Z",
		Setup: []result.Field{
			must("full-nodes", "600"),
			must("radius", "6"),
			must("load.kind", "upload"),
			must("load.chunks", "1500"),
			field("nodes.radius", "420 x 6, 100 x 5, 80 x 6"),
			field("nodes.reachable", "560 x yes, 25 x no, 15 x yes"),
			field("nodes.public", "560 x yes, 40 x no"),
			field("origin.full-node", "no"),
		},
		Unit: result.Unit{Name: "chunk", Count: 1500},
		Nodes: []result.NodeSet{
			{
				Name: "origin", Role: "origin", Count: 1, Version: "candidate", Bee: "v2.8.5",
				Attrs:   []result.Field{field("kind", "light node")},
				Metrics: result.Metrics{"total_requests": 1500},
			},
			group("normal", 420, "6", "yes", "yes", 3895),
			group("doubled", 100, "5", "yes", "yes", 205),
			group("slow", 40, "6", "yes", "yes", 261),
			group("unreachable", 25, "6", "no", "no", 11),
			group("not-public", 15, "6", "yes", "no", 437),
		},
		Measured: []result.Value{
			{Name: "not_synced", Value: 0, Failure: true},
			{Name: "streams_per_chunk", Value: 10.143},
		},
		WallSeconds: 1.286001209,
	}
	if got := loadLine(t, oldMixedNodes); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestOldFullNodeOrigin(t *testing.T) {
	t.Parallel()

	r := loadLine(t, oldFullNodeOrigin)
	if got, want := r.Setup[len(r.Setup)-1], field("origin.full-node", "yes"); got != want {
		t.Errorf("setup: got %+v, want %+v", got, want)
	}
	want := result.NodeSet{
		Name: "origin", Role: "origin", Count: 1, Version: "candidate", Bee: "v2.8.5",
		Attrs:   []result.Field{field("kind", "full node")},
		Metrics: result.Metrics{"total_requests": 1500},
	}
	if got := r.Nodes[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("origin:\ngot  %+v\nwant %+v", got, want)
	}
}

func TestOldLineKeepsBeeVersions(t *testing.T) {
	t.Parallel()

	var got [][3]string
	for _, set := range loadLine(t, oldTwoVersions).Nodes {
		got = append(got, [3]string{set.Name, set.Version, set.Bee})
	}
	want := [][3]string{
		{"origin", "previous", "v2.8.4"},
		{"upgraded", "candidate", "v2.8.5"},
		{"old", "older", "v2.8.3"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// A file can have an old run with two seeds and then a run in format 2.
func TestLoadMixedFile(t *testing.T) {
	t.Parallel()

	const oldID = "20261222T145828Z"
	secondSeed := strings.Replace(oldMixedNodes, `"seed":1`, `"seed":2`, 1)
	path := writeFile(t, oldMixedNodes, secondSeed)
	for _, r := range loadRun(t, path, oldID) {
		r.Run = "new-run"
		if err := result.Append(path, r); err != nil {
			t.Fatal(err)
		}
	}

	newRun, oldRun := loadRun(t, path, ""), loadRun(t, path, oldID)
	wantRows(t, newRun, "new-run seed 1", "new-run seed 2")
	wantRows(t, oldRun, oldID+" seed 1", oldID+" seed 2")
	if _, err := result.Compare("old", oldRun, "new", newRun); err != nil {
		t.Errorf("compare the old run with the new one: %v", err)
	}
}
