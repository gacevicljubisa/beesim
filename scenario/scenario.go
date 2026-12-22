// Package scenario is the format of a scenario file: the Bee versions, the
// network, the load and the stop rule of a run. validate.go has the checks
// and the default values.
package scenario

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Candidate is the name of the Bee version that the simulator is built with.
const Candidate = "candidate"

// Scenario is one network, one load and the Bee versions of the nodes.
type Scenario struct {
	// Simulator is the folder of the simulator that runs the scenario.
	Simulator string `yaml:"simulator"`
	// About says in one line what the scenario is for.
	About   string  `yaml:"about"`
	Bee     Bee     `yaml:"bee"`
	Network Network `yaml:"network"`
	Load    Load    `yaml:"load"`
	Model   Model   `yaml:"model"`
	Stop    Stop    `yaml:"stop"`
	// Seeds: the scenario runs once for each seed. A seed fixes the
	// addresses, the peer tables and the chunks. Default [1].
	Seeds []int64 `yaml:"seeds"`
}

// Bee names the code of the nodes. A reference is a tag, a commit or a branch
// of github.com/ethersphere/bee, or the path of a local checkout.
type Bee struct {
	// Candidate is the Bee module the simulator is built with.
	Candidate string `yaml:"candidate"`
	// Other maps a name to a reference. The simulated package of each one is
	// copied next to the candidate, so nodes of all versions run in one network.
	Other map[string]string `yaml:"other"`
}

type Network struct {
	// Radius is the storage radius of the network.
	Radius     uint8       `yaml:"radius"`
	NodeGroups []NodeGroup `yaml:"node-groups"`
	Origin     Origin      `yaml:"origin"`
	// RadiusTransition moves the network from radius-1 to the radius during
	// the upload. Every node at the radius of the network changes at its own
	// time between 8 s and 28 s. The value says when the origin changes:
	// "early" or "late".
	RadiusTransition string `yaml:"radius-transition"`
}

// NodeGroup is a number of full nodes of one kind.
type NodeGroup struct {
	Name  string `yaml:"name"`
	Count int    `yaml:"count"`
	// Version is "candidate" or a name of bee.other.
	Version string `yaml:"version"`
	// Reachable says how the peers of a node see it. Default true.
	Reachable *bool `yaml:"reachable"`
	// Public says how the node sees itself. Default: the same as Reachable.
	Public *bool `yaml:"public"`
	// Radius of the nodes. Default: the radius of the network.
	Radius *uint8 `yaml:"radius"`
	// ExtraLatency is added to every link of a node.
	ExtraLatency time.Duration `yaml:"extra-latency"`
	// StallShare is the share of the streams to a node that get no answer.
	StallShare float64 `yaml:"stall-share"`
	// Fault makes the nodes unable to forward for a time.
	Fault *Fault `yaml:"fault"`
}

// Fault is a time in which a node cannot forward.
type Fault struct {
	// Kind is "warmup" (the node gives an error for every chunk outside of
	// its neighborhood), "no-peers" or "missing-peers".
	Kind string `yaml:"kind"`
	// Until is the end of the fault in network time. Default: the whole run.
	Until time.Duration `yaml:"until"`
	// MissingShare is the share of its peers that a node of kind
	// "missing-peers" does not have. Default 0.5.
	MissingShare float64 `yaml:"missing-share"`
}

// Origin is the node that uploads.
type Origin struct {
	// Version is "candidate" or a name of bee.other. Default "candidate".
	Version  string `yaml:"version"`
	FullNode bool   `yaml:"full-node"`
	// OverlayPrefix is the hex prefix of the overlay address of the origin.
	OverlayPrefix string `yaml:"overlay-prefix"`
	// MissingPeersShare: the origin does not have this share of its peers in
	// the bins below the radius (a node with few connections).
	MissingPeersShare float64 `yaml:"missing-peers-share"`
	// Outage is a time in which no stream of the origin opens.
	Outage *Outage `yaml:"outage"`
	// RadiusChange changes the radius of the origin during the upload:
	// "step" (radius-1 for 12 s, then the radius), "down" (the opposite) or
	// "flap" (a change every 4 s).
	RadiusChange string `yaml:"radius-change"`
}

// Outage is a part of the upload, in network time.
type Outage struct {
	From  time.Duration `yaml:"from"`
	Until time.Duration `yaml:"until"`
}

type Load struct {
	// Kind is "upload" (chunks with random addresses), "hot-neighborhood"
	// (single owner chunks into one neighborhood) or "near-origin" (single
	// owner chunks close to the origin: at proximity radius-1, radius-2 and
	// radius-3 to it in turn).
	Kind   string `yaml:"kind"`
	Chunks int    `yaml:"chunks"`
	// ProximityOffset moves the proximity of the "near-origin" chunks.
	ProximityOffset int `yaml:"proximity-offset"`
}

type Model struct {
	// Credit is "off", "discrete" (pseudosettle as in Bee: one refresh per
	// second per pair of nodes) or "continuous".
	Credit string `yaml:"credit"`
	// CreditThreshold is the payment threshold. Default 13,500,000.
	CreditThreshold float64 `yaml:"credit-threshold"`
	// CreditRefreshRate is the refresh per second. Default 4,500,000.
	CreditRefreshRate float64 `yaml:"credit-refresh-rate"`
	// HealthyShare is the share of its peers that a node sees as healthy. Default 0.32.
	HealthyShare float64 `yaml:"healthy-share"`
	// UnhealthyLatency is added to a link when the sender sees the receiver
	// as not healthy.
	UnhealthyLatency time.Duration `yaml:"unhealthy-latency"`
	// StreamResetShare is the share of the streams that end with an error.
	StreamResetShare float64 `yaml:"stream-reset-share"`
	// DeadNeighborhoodShare is the share of the neighborhoods whose nodes
	// answer no stream. DeadPrefix does the same for the nodes whose overlay
	// address starts with this hex prefix.
	DeadNeighborhoodShare float64 `yaml:"dead-neighborhood-share"`
	DeadPrefix            string  `yaml:"dead-prefix"`
}

// Stop ends a run that does not end by itself.
type Stop struct {
	// NetworkTime: no new stream opens after this time.
	NetworkTime time.Duration `yaml:"network-time"`
	// SameChunkSameNode: the run stops when one node got one chunk this many
	// times from other nodes.
	SameChunkSameNode int `yaml:"same-chunk-same-node"`
}

// LoadFile reads and checks a scenario file.
func LoadFile(path string) (*Scenario, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var s Scenario
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("scenario %s: %w", path, err)
	}
	if err := s.validate(); err != nil {
		return nil, fmt.Errorf("scenario %s: %w", path, err)
	}
	return &s, nil
}

// Name is the name of a scenario: its file name without the extension.
func Name(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// Nodes is the number of full nodes of the network.
func (s *Scenario) Nodes() int {
	n := 0
	for _, g := range s.Network.NodeGroups {
		n += g.Count
	}
	return n
}

// Versions returns the names of the Bee versions that the nodes of the
// scenario run, "candidate" among them when a node runs it.
func (s *Scenario) Versions() map[string]bool {
	used := map[string]bool{s.Network.Origin.Version: true}
	for _, g := range s.Network.NodeGroups {
		used[g.Version] = true
	}
	return used
}
