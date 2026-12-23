package network

import (
	"time"

	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// Params describes the network of one run.
type Params struct {
	Seed int64
	// Radius is the storage radius of the network.
	Radius uint8
	// Groups are the full nodes. The origin is one more node.
	Groups []Group
	Origin Origin

	// HealthyShare is the share of its peers that a node sees as healthy.
	HealthyShare float64
	// UnhealthyLatency is added to a link when the sender sees the receiver
	// as not healthy.
	UnhealthyLatency time.Duration
	// RadiusTransition moves the network from radius-1 to the radius during
	// the run: every full node at the radius of the network changes at its
	// own time between transitionStart and transitionEnd. The origin changes
	// at the start (scenario.TransitionEarly) or at the end (scenario.TransitionLate).
	RadiusTransition scenario.RadiusTransition
	// StreamResetShare is the share of the streams that end with an error.
	StreamResetShare float64
	// DeadNeighborhoodShare is the share of the neighborhoods whose nodes
	// answer no stream. DeadPrefix does the same for the nodes whose overlay
	// address starts with this hex prefix. The nodes stay in the peer tables
	// of the others.
	DeadNeighborhoodShare float64
	DeadPrefix            string

	Credit CreditParams
}

// Nodes is the number of full nodes.
func (p Params) Nodes() int {
	n := 0
	for _, g := range p.Groups {
		n += g.Count
	}
	return n
}

// Group is a number of full nodes of one kind.
type Group struct {
	Name  string
	Count int
	// Version is the name of the Bee version that the nodes run.
	Version string
	Radius  uint8
	// Reachable says how the peers of a node see it, Public how the node sees
	// itself.
	Reachable bool
	Public    bool
	// ExtraLatency is added to every link of a node.
	ExtraLatency time.Duration
	// StallShare is the share of the streams to a node that get no answer.
	StallShare float64
	Fault      *Fault
}

// Fault makes a node unable to forward for a time.
type Fault struct {
	Kind scenario.FaultKind
	// Until is the end of the fault in network time; 0 is the whole run.
	Until time.Duration
	// MissingShare is the share of its peers that a node with the fault
	// scenario.FaultMissingPeers misses.
	MissingShare float64
}

// wholeRun is the length of a fault with no end: longer than every run, and
// small enough to add to a time.
const wholeRun = time.Duration(1<<62 - 1)

// end returns the time at which the fault of a node born at born ends.
func (f *Fault) end(born time.Time) time.Time {
	if f.Until > 0 {
		return born.Add(f.Until)
	}
	return born.Add(wholeRun)
}

// RadiusChange says how the radius of the origin changes during the run.
// Empty: it does not change.
type RadiusChange string

const (
	RadiusStep RadiusChange = "step" // radius-1 for radiusStep, then the radius
	RadiusDown RadiusChange = "down" // the radius for radiusStep, then radius-1
	RadiusFlap RadiusChange = "flap" // a change between the two every radiusFlap
)

// Valid reports whether c is empty or one of the changes.
func (c RadiusChange) Valid() bool {
	return c == "" || c == RadiusStep || c == RadiusDown || c == RadiusFlap
}

// Origin is the node that starts the load. No node has it as a peer.
type Origin struct {
	// Version is the name of the Bee version that the origin runs.
	Version string
	// FullNode makes the origin a full node. By default it is a light node.
	FullNode bool
	// OverlayPrefix is the hex prefix of the overlay address of the origin.
	OverlayPrefix string
	// MissingPeersShare: the origin does not have this share of its peers in
	// the bins below the radius (a node with few connections).
	MissingPeersShare float64
	// From OutageFrom to OutageUntil of the run no stream of the origin opens.
	OutageFrom, OutageUntil time.Duration
	// RadiusChange changes the radius of the origin during the run.
	RadiusChange RadiusChange
}

// CreditParams are the numbers of the credit model.
type CreditParams struct {
	// Mode: the zero value is the same as scenario.CreditOff.
	Mode scenario.CreditMode
	// Threshold is the payment threshold, RefreshRate the refresh per second.
	Threshold   float64
	RefreshRate float64
}

// ParamsFromScenario turns the shared part of a scenario and one seed
// into the parameters of the network. The origin is left empty.
func ParamsFromScenario(sc *scenario.Scenario, seed int64) Params {
	m := sc.Model
	p := Params{
		Seed:                  seed,
		Radius:                sc.Network.Radius,
		HealthyShare:          m.HealthyShare,
		UnhealthyLatency:      m.UnhealthyLatency,
		RadiusTransition:      sc.Network.RadiusTransition,
		StreamResetShare:      m.StreamResetShare,
		DeadNeighborhoodShare: m.DeadNeighborhoodShare,
		DeadPrefix:            m.DeadPrefix,
		Credit:                CreditParams{Mode: m.Credit, Threshold: m.CreditThreshold, RefreshRate: m.CreditRefreshRate},
	}
	for _, g := range sc.Network.NodeGroups {
		p.Groups = append(p.Groups, groupFromScenario(g, p.Radius))
	}
	return p
}

// groupFromScenario returns the node group. radius is the radius of the network.
func groupFromScenario(g scenario.NodeGroup, radius uint8) Group {
	grp := Group{
		Name: g.Name, Count: g.Count, Version: g.Version,
		Radius: radius, Reachable: true,
		ExtraLatency: g.ExtraLatency, StallShare: g.StallShare,
	}
	if g.Radius != nil {
		grp.Radius = *g.Radius
	}
	if g.Reachable != nil {
		grp.Reachable = *g.Reachable
	}
	// a node sees itself as its peers see it, unless the scenario says otherwise
	grp.Public = grp.Reachable
	if g.Public != nil {
		grp.Public = *g.Public
	}
	if f := g.Fault; f != nil {
		grp.Fault = &Fault{Kind: f.Kind, Until: f.Until, MissingShare: f.MissingShare}
	}
	return grp
}
