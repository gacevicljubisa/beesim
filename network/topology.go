package network

import (
	"slices"
	"time"

	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/ethersphere/bee/v2/pkg/topology"
)

// Topology is a topology.Driver over the fixed peer table of one node.
// ClosestPeer and the two iterators follow kademlia.Kad of Bee. No peer is a
// bootnode. Only the methods that pushsync and retrieval call are
// implemented; a call of another method ends the run with a nil pointer
// error.
type Topology struct {
	topology.Driver
	base  swarm.Address
	peers []peer
	// OldClosestPeer selects the ClosestPeer rule of Bee v2.8.3 and older. The
	// simulator sets it from the Bee version of the node.
	OldClosestPeer bool
	// private makes the node take itself for not reachable
	private bool
	// until faultEnd the node misses faultShare of its peers
	faultEnd   time.Time
	faultShare float64
}

// Topology returns the topology driver of node i. born is the start time of
// the node: a fault of its node group ends relative to it.
func (g *Graph) Topology(i int, born time.Time) *Topology {
	t := &Topology{base: g.Addrs[i], peers: g.peers[i], private: g.Private[i]}
	if f := g.fault(i); f != nil {
		switch f.Kind {
		case FaultNoPeers:
			t.faultEnd, t.faultShare = f.end(born), 1
		case FaultMissingPeers:
			t.faultEnd, t.faultShare = f.end(born), f.MissingShare
		}
	}
	return t
}

func (t *Topology) pass(p peer, f topology.Select) bool {
	if t.faultShare > 0 && unit(uint64(t.base.Bytes()[0])<<16|uint64(t.base.Bytes()[1])<<8|uint64(t.base.Bytes()[2]), drawMissingPeer, uint64(p.idx)) < t.faultShare && time.Now().Before(t.faultEnd) {
		return false
	}
	return (!f.Healthy || p.healthy) && (!f.Reachable || p.reachable)
}

func (t *Topology) IsReachable() bool { return !t.private }

func (t *Topology) EachConnectedPeer(f topology.EachPeerFunc, filter topology.Select) error {
	for _, v := range slices.Backward(t.peers) {
		if !t.pass(v, filter) {
			continue
		}
		if stop, _, err := f(v.addr, v.po); stop || err != nil {
			return err
		}
	}
	return nil
}

func (t *Topology) EachConnectedPeerRev(f topology.EachPeerFunc, filter topology.Select) error {
	for _, p := range t.peers {
		if !t.pass(p, filter) {
			continue
		}
		if stop, _, err := f(p.addr, p.po); stop || err != nil {
			return err
		}
	}
	return nil
}

func (t *Topology) ClosestPeer(addr swarm.Address, includeSelf bool, filter topology.Select, skipPeers ...swarm.Address) (swarm.Address, error) {
	if len(t.peers) == 0 {
		return swarm.Address{}, topology.ErrNotFound
	}
	closest := swarm.ZeroAddress
	// The old rule takes the node itself as a candidate only when the node
	// takes itself for reachable.
	if includeSelf && (!t.OldClosestPeer || !t.private) {
		closest = t.base
	}
	prox := swarm.Proximity(t.base.Bytes(), addr.Bytes())
	_ = t.EachConnectedPeerRev(func(peer swarm.Address, bin uint8) (bool, bool, error) {
		if swarm.ContainsAddress(skipPeers, peer) {
			return false, false, nil
		}
		// The old rule stops at the first bin that is deeper than the
		// proximity of the node to the address.
		if t.OldClosestPeer && bin > prox && !closest.IsZero() {
			return true, false, nil
		}
		if closest.IsZero() {
			closest = peer
			return false, false, nil
		}
		if closer, _ := peer.Closer(addr, closest); closer {
			closest = peer
		}
		return false, false, nil
	}, filter)
	if closest.IsZero() {
		return swarm.Address{}, topology.ErrNotFound
	}
	if closest.Equal(t.base) {
		return swarm.Address{}, topology.ErrWantSelf
	}
	return closest, nil
}
