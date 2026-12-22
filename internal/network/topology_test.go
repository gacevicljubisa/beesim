package network

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/ethersphere/bee/v2/pkg/topology"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

func TestClosestPeerFingerprint(t *testing.T) {
	g := NewGraph(pinParams())
	for _, tc := range []struct {
		name string
		old  bool
		want string
	}{
		{"rule of today", false, "77ed37cf74be0d56f0437243fc7fd1bd898f1ce114810ba26f3856815f6472f6"},
		{"older rule", true, "a20921d2efba59a8cd96c5559ee5c01edc0b56fb1005b0b50137a2590be424bc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := closestFingerprint(g, tc.old); got != tc.want {
				t.Errorf("fingerprint = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestOldRuleNeverWantsSelf(t *testing.T) {
	g := NewGraph(pinParams())
	if !g.Nodes[0].Private {
		t.Fatal("node 0 is public, the test needs a node that is not")
	}
	top := g.Topology(0, time.Unix(0, 0))

	_, err := top.ClosestPeer(g.Nodes[0].Addr, true, topology.Select{})
	if !errors.Is(err, topology.ErrWantSelf) {
		t.Errorf("rule of today: error = %v, want %v", err, topology.ErrWantSelf)
	}

	top.OldClosestPeer = true
	if _, err := top.ClosestPeer(g.Nodes[0].Addr, true, topology.Select{}); err != nil {
		t.Errorf("older rule: %v", err)
	}
}

// connected returns the peers that EachConnectedPeer of the topology gives.
func connected(t *testing.T, top *Topology) []string {
	t.Helper()
	var peers []string
	err := top.EachConnectedPeer(func(addr swarm.Address, _ uint8) (bool, bool, error) {
		peers = append(peers, addr.String())
		return false, false, nil
	}, topology.Select{})
	if err != nil {
		t.Fatal(err)
	}
	return peers
}

func TestFaultHidesPeers(t *testing.T) {
	// the node is the first one of group b, which gets the fault
	faulty := func(f *Fault) (*Graph, int) {
		p := pinParams()
		p.Groups[1].Fault = f
		g := NewGraph(p)
		return g, firstOfGroup(g, 1)
	}

	t.Run("no peers for a time", func(t *testing.T) {
		g, i := faulty(&Fault{Kind: scenario.FaultNoPeers, Until: 5 * time.Second})
		synctest.Test(t, func(t *testing.T) {
			top := g.Topology(i, time.Now())

			time.Sleep(5*time.Second - time.Nanosecond)
			if got := len(connected(t, top)); got != 0 {
				t.Errorf("before the end of the fault: %d peers, want 0", got)
			}
			time.Sleep(time.Nanosecond)
			if got, want := len(connected(t, top)), len(g.peers[i]); got != want {
				t.Errorf("after the fault: %d peers, want %d", got, want)
			}
		})
	})

	t.Run("missing peers for the whole run", func(t *testing.T) {
		g, i := faulty(&Fault{Kind: scenario.FaultMissingPeers, MissingShare: 0.5})
		synctest.Test(t, func(t *testing.T) {
			top := g.Topology(i, time.Now())

			first := connected(t, top)
			if len(first) == 0 || len(first) >= len(g.peers[i]) {
				t.Errorf("%d of %d peers, want some but not all", len(first), len(g.peers[i]))
			}
			time.Sleep(time.Hour)
			if second := connected(t, top); !slices.Equal(first, second) {
				t.Errorf("the second call gives other peers: %v, first %v", second, first)
			}
		})
	})
}
