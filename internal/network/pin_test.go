package network

// Helpers of the tests that pin the model: a network, and hashes of what the
// model says about it. A change of the code must not change the hashes.

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"time"

	"github.com/ethersphere/bee/v2/pkg/cac"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/ethersphere/bee/v2/pkg/topology"
)

// pinParams is the network of the pinned values.
func pinParams() Params {
	return Params{
		Seed: 7, Radius: 4, HealthyShare: 0.32,
		Groups: []Group{
			{Name: "a", Count: 60, Version: "candidate", Radius: 4, Reachable: true, Public: true},
			{Name: "b", Count: 20, Version: "old", Radius: 3, Reachable: false, Public: false},
		},
		Origin: Origin{Version: "candidate", MissingPeersShare: 0.25},
	}
}

// firstOfGroup returns the index of the first node of the node group.
func firstOfGroup(g *Graph, group int) int {
	return slices.IndexFunc(g.Nodes, func(n Node) bool { return n.Group == group })
}

// fingerprint hashes, for every node in index order: key, address, version,
// group (as int64), radius, private, hidden; then for every peer in table
// order: index, proximity order, healthy, reachable. Numbers are 8 bytes,
// big endian; a bool is the number 1 or 0.
func fingerprint(g *Graph) string {
	h := sha256.New()
	number := func(v uint64) { h.Write(binary.BigEndian.AppendUint64(nil, v)) }
	boolean := func(b bool) {
		if b {
			number(1)
			return
		}
		number(0)
	}
	for i := range g.Nodes {
		// when Node changes, change these lines and not what is hashed
		node := g.Nodes[i]
		key, addr, version := node.Key, node.Addr, node.Version
		group, radius, private, hidden := node.Group, node.Radius, node.Private, node.hidden
		peers := g.peers[i]

		h.Write(key)
		h.Write(addr.Bytes())
		h.Write([]byte(version))
		number(uint64(int64(group)))
		number(uint64(radius))
		boolean(private)
		boolean(hidden)
		for _, p := range peers {
			number(uint64(p.idx))
			number(uint64(p.po))
			boolean(p.healthy)
			boolean(p.reachable)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// pinAddresses returns n chunk addresses: the address of cac.New over 16
// bytes, the seed then the index, each 8 bytes, big endian. It does not
// use the load of a simulator, so it stays in this package.
func pinAddresses(seed int64, n int) []swarm.Address {
	addrs := make([]swarm.Address, n)
	for i := range addrs {
		data := binary.BigEndian.AppendUint64(nil, uint64(seed))
		data = binary.BigEndian.AppendUint64(data, uint64(i))
		ch, err := cac.New(data)
		if err != nil {
			panic(err)
		}
		addrs[i] = ch.Address()
	}
	return addrs
}

// closestFingerprint hashes, for every node, for pinAddresses(seed of the
// graph, 64), for includeSelf false then true, for the filters {} then
// {Reachable: true, Healthy: true}: the address that ClosestPeer returns,
// or the text of its error. old sets Topology.OldClosestPeer. The nodes
// are made with g.Topology(i, time.Unix(0, 0)).
func closestFingerprint(g *Graph, old bool) string {
	h := sha256.New()
	addrs := pinAddresses(g.Params.Seed, 64)
	filters := []topology.Select{{}, {Reachable: true, Healthy: true}}
	for i := range g.Nodes {
		top := g.Topology(i, time.Unix(0, 0))
		top.OldClosestPeer = old
		for _, addr := range addrs {
			for _, includeSelf := range []bool{false, true} {
				for _, filter := range filters {
					closest, err := top.ClosestPeer(addr, includeSelf, filter)
					if err != nil {
						h.Write([]byte(err.Error()))
						continue
					}
					h.Write(closest.Bytes())
				}
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
