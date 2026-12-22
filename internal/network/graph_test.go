package network

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
)

func TestGraphFingerprint(t *testing.T) {
	const want = "d85eddf62bfc0e648998beb09935fd84812b14b3f5803c8cc5864678beb720c5"
	g := NewGraph(pinParams())
	if got := fingerprint(g); got != want {
		t.Errorf("fingerprint = %s, want %s", got, want)
	}
	if len(g.Nodes) != 81 || g.Origin != 80 {
		t.Fatalf("%d nodes with origin %d, want 81 with origin 80", len(g.Nodes), g.Origin)
	}
	if got := len(g.peers[g.Origin]); got != 30 {
		t.Errorf("the origin has %d peers, want 30", got)
	}
	if got := len(g.peers[0]); got != 54 {
		t.Errorf("node 0 has %d peers, want 54", got)
	}
}

func TestGraphInvariants(t *testing.T) {
	p := pinParams()
	g := NewGraph(p)

	hoods := make(map[string]bool)
	for i := range g.Origin {
		hoods[neighborhood(p.Radius, g.Nodes[i].Addr)] = true
	}
	if len(hoods) != 16 {
		t.Errorf("%d neighborhoods have a full node, want 16", len(hoods))
	}

	hasPeer := func(i, j int) bool {
		return slices.ContainsFunc(g.peers[i], func(p peer) bool { return p.idx == j })
	}
	for i := range g.Nodes {
		if hasPeer(i, i) {
			t.Errorf("node %d is its own peer", i)
		}
		if hasPeer(i, g.Origin) {
			t.Errorf("node %d has the origin as a peer", i)
		}
	}
	for i := range g.Origin {
		for j := range g.Origin {
			if hasPeer(i, j) != hasPeer(j, i) {
				t.Errorf("the link of nodes %d and %d is not symmetric", i, j)
			}
		}
	}
}

// Public is how a node sees itself, Reachable is how its peers see it. The two
// are equal in the groups of pinParams, so the fingerprint cannot tell them
// apart.
func TestPublicAndReachable(t *testing.T) {
	p := pinParams()
	p.Groups[0].Reachable, p.Groups[0].Public = true, false
	p.Groups[1].Reachable, p.Groups[1].Public = false, true
	g := NewGraph(p)

	if n := g.Nodes[firstOfGroup(g, 0)]; !n.Private || n.hidden {
		t.Errorf("reachable and not public: private %t, hidden %t, want true, false", n.Private, n.hidden)
	}
	if n := g.Nodes[firstOfGroup(g, 1)]; n.Private || !n.hidden {
		t.Errorf("public and not reachable: private %t, hidden %t, want false, true", n.Private, n.hidden)
	}
}

func TestSplitGroupKeepsNodes(t *testing.T) {
	whole := pinParams()
	split := pinParams()
	a, a2 := split.Groups[0], split.Groups[0]
	a.Count, a2.Count, a2.Name = 40, 20, "a2"
	split.Groups = []Group{a, a2, split.Groups[1]}

	one, two := NewGraph(whole), NewGraph(split)

	if len(one.Nodes) != len(two.Nodes) {
		t.Fatalf("%d nodes, want %d", len(two.Nodes), len(one.Nodes))
	}
	for i := range one.Nodes {
		if !bytes.Equal(one.Nodes[i].Key, two.Nodes[i].Key) {
			t.Errorf("the keys of node %d differ", i)
		}
		if !one.Nodes[i].Addr.Equal(two.Nodes[i].Addr) {
			t.Errorf("the addresses of node %d differ", i)
		}
	}
	if !reflect.DeepEqual(one.peers, two.peers) {
		t.Error("the peer tables differ")
	}
}
