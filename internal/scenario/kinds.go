package scenario

// CreditMode says how the nodes give credit to each other.
type CreditMode string

const (
	CreditOff        CreditMode = "off"        // no limit
	CreditDiscrete   CreditMode = "discrete"   // as in Bee: one refresh per second per pair of nodes
	CreditContinuous CreditMode = "continuous" // the debt goes down all the time
)

// Valid reports whether m is one of the modes.
func (m CreditMode) Valid() bool {
	switch m {
	case CreditOff, CreditDiscrete, CreditContinuous:
		return true
	}
	return false
}

// FaultKind says why a node cannot forward.
type FaultKind string

const (
	FaultWarmup       FaultKind = "warmup"        // the node reports that it is not stabilized
	FaultNoPeers      FaultKind = "no-peers"      // the node has no peers
	FaultMissingPeers FaultKind = "missing-peers" // the node misses a share of its peers
)

// Valid reports whether k is one of the kinds.
func (k FaultKind) Valid() bool {
	switch k {
	case FaultWarmup, FaultNoPeers, FaultMissingPeers:
		return true
	}
	return false
}

// RadiusTransition says when the origin changes its radius in a network that
// moves to a new radius. Empty: the network does not move.
type RadiusTransition string

const (
	TransitionEarly RadiusTransition = "early"
	TransitionLate  RadiusTransition = "late"
)

// Valid reports whether t is empty or one of the two times.
func (t RadiusTransition) Valid() bool {
	switch t {
	case "", TransitionEarly, TransitionLate:
		return true
	}
	return false
}
