package result

import (
	"encoding/json"
	"errors"
	"strconv"
)

// resultV1 is a line of a results file from before format 2. Only the
// pushsync simulator wrote such lines, so this file knows its terms: one
// origin that uploads chunks to node groups.
type resultV1 struct {
	Scenario    string    `json:"scenario"`
	Simulator   string    `json:"simulator"`
	Run         string    `json:"run"`
	Seed        int64     `json:"seed"`
	Time        string    `json:"time"`
	Nodes       int       `json:"nodes"` // full nodes; the origin is one more node
	Radius      uint8     `json:"radius"`
	Load        string    `json:"load"`
	Chunks      int       `json:"chunks"`
	Origin      originV1  `json:"origin"`
	Groups      []groupV1 `json:"groups"`
	Measured    []Value   `json:"measured"`
	Stopped     string    `json:"stopped"`
	Notes       []string  `json:"notes"`
	WallSeconds float64   `json:"wall_seconds"`
}

type originV1 struct {
	Version  string  `json:"version"`
	Bee      string  `json:"bee"`
	FullNode bool    `json:"full_node"`
	Metrics  Metrics `json:"metrics"`
}

type groupV1 struct {
	Name      string  `json:"name"`
	Nodes     int     `json:"nodes"`
	Version   string  `json:"version"`
	Bee       string  `json:"bee"`
	Reachable bool    `json:"reachable"`
	Public    bool    `json:"public"`
	Radius    uint8   `json:"radius"`
	Metrics   Metrics `json:"metrics"`
}

// parseV1 reads a line from before format 2 and turns it into a Result.
func parseV1(line []byte) (Result, error) {
	var old resultV1
	if err := json.Unmarshal(line, &old); err != nil {
		return Result{}, err
	}
	if old.Chunks <= 0 && old.Nodes <= 0 && old.Scenario == "" {
		return Result{}, errors.New("not a result line")
	}
	return Result{
		Format:      Format,
		Scenario:    old.Scenario,
		Simulator:   old.Simulator,
		Run:         old.Run,
		Seed:        old.Seed,
		Time:        old.Time,
		Setup:       old.setup(),
		Unit:        Unit{Name: "chunk", Count: old.Chunks},
		Nodes:       old.nodeSets(),
		Measured:    old.Measured,
		Stopped:     old.Stopped,
		Notes:       old.Notes,
		WallSeconds: old.WallSeconds,
	}, nil
}

// setup returns the settings that the line has values for. The names and the
// text of the values are the ones that the pushsync simulator writes
// (simulators/pushsync/setup.go), so an old run can be compared with a new one.
func (old resultV1) setup() []Field {
	var (
		counts                    []int
		radius, reachable, public []string
	)
	for _, g := range old.Groups {
		counts = append(counts, g.Nodes)
		radius = append(radius, strconv.Itoa(int(g.Radius)))
		reachable = append(reachable, YesNo(g.Reachable))
		public = append(public, YesNo(g.Public))
	}
	return []Field{
		{Name: "full-nodes", Value: strconv.Itoa(old.Nodes), MustMatch: true},
		{Name: "radius", Value: strconv.Itoa(int(old.Radius)), MustMatch: true},
		{Name: "load.kind", Value: old.Load, MustMatch: true},
		{Name: "load.chunks", Value: strconv.Itoa(old.Chunks), MustMatch: true},
		{Name: "nodes.radius", Value: RunLengths(counts, radius)},
		{Name: "nodes.reachable", Value: RunLengths(counts, reachable)},
		{Name: "nodes.public", Value: RunLengths(counts, public)},
		{Name: "origin.full-node", Value: YesNo(old.Origin.FullNode)},
	}
}

// nodeSets returns the origin and then the node groups.
func (old resultV1) nodeSets() []NodeSet {
	kind := "light node"
	if old.Origin.FullNode {
		kind = "full node"
	}
	sets := []NodeSet{{
		Name: "origin", Role: "origin", Count: 1,
		Version: old.Origin.Version, Bee: old.Origin.Bee,
		Attrs:   []Field{{Name: "kind", Value: kind}},
		Metrics: old.Origin.Metrics,
	}}
	for _, g := range old.Groups {
		sets = append(sets, NodeSet{
			Name: g.Name, Count: g.Nodes, Version: g.Version, Bee: g.Bee,
			Attrs: []Field{
				{Name: "radius", Value: strconv.Itoa(int(g.Radius))},
				{Name: "reachable", Value: YesNo(g.Reachable)},
				{Name: "public", Value: YesNo(g.Public)},
			},
			Metrics: g.Metrics,
		})
	}
	return sets
}
