package network

import "time"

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
	// at the start (TransitionEarly) or at the end (TransitionLate).
	RadiusTransition string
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

// Kinds of Fault.
const (
	FaultWarmup       = "warmup"        // the node reports that it is not stabilized
	FaultNoPeers      = "no-peers"      // the node has no peers
	FaultMissingPeers = "missing-peers" // the node misses MissingShare of its peers
)

// Fault makes a node unable to forward for a time.
type Fault struct {
	Kind string
	// Until is the end of the fault in network time; 0 is the whole run.
	Until        time.Duration
	MissingShare float64
}

// end returns the time at which the fault of a node born at born ends.
func (f *Fault) end(born time.Time) time.Time {
	if f.Until > 0 {
		return born.Add(f.Until)
	}
	return born.Add(time.Duration(1<<62 - 1))
}

// Values of Params.RadiusTransition and Origin.RadiusChange.
const (
	TransitionEarly = "early"
	TransitionLate  = "late"

	RadiusStep = "step" // radius-1 for radiusStep, then the radius
	RadiusDown = "down" // the radius for radiusStep, then radius-1
	RadiusFlap = "flap" // a change between the two every radiusFlap
)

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
	RadiusChange string
}

// Kinds of credit.
const (
	CreditOff        = ""           // no limit
	CreditDiscrete   = "discrete"   // as in Bee: one refresh per second per pair of nodes
	CreditContinuous = "continuous" // the debt goes down all the time
)

// CreditParams are the numbers of the credit model.
type CreditParams struct {
	Mode string
	// Threshold is the payment threshold, RefreshRate the refresh per second.
	Threshold   float64
	RefreshRate float64
}
