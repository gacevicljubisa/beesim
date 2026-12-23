package pushsync

import (
	"slices"
	"testing"

	"github.com/ethersphere/bee/v2/pkg/soc"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/gacevicljubisa/beesim/internal/network"
)

// loadParams is the network of the pinned values in package network. The
// first address of the upload depends on its seed.
func loadParams() network.Params {
	return network.Params{
		Seed: 7, Radius: 4, HealthyShare: 0.32,
		Groups: []network.Group{
			{Name: "a", Count: 60, Version: "candidate", Radius: 4, Reachable: true, Public: true},
			{Name: "b", Count: 20, Version: "old", Radius: 3, Reachable: false, Public: false},
		},
		Origin: network.Origin{Version: "candidate", MissingPeersShare: 0.25},
	}
}

func TestChunks(t *testing.T) {
	g := network.NewGraph(loadParams())
	addresses := func(l Load) []string {
		var out []string
		for _, ch := range makeChunks(g, l) {
			out = append(out, ch.Address().String())
		}
		return out
	}

	t.Run("upload", func(t *testing.T) {
		const want = "a2becece9432743636e492aa0f56b4f5f46565e3c27edc064e93d01778c361f4"
		load := Load{Kind: LoadUpload, Chunks: 3}
		first := addresses(load)
		if len(first) != 3 || first[0] != want {
			t.Fatalf("addresses = %v, want 3 that start with %s", first, want)
		}
		if second := addresses(load); !slices.Equal(first, second) {
			t.Errorf("the second call gives %v, first %v", second, first)
		}
	})

	t.Run("hot neighborhood", func(t *testing.T) {
		chunks := makeChunks(g, Load{Kind: LoadHotNeighborhood, Chunks: 3})
		if len(chunks) != 3 {
			t.Fatalf("%d chunks, want 3", len(chunks))
		}
		for _, ch := range chunks {
			if b := ch.Address().Bytes(); b[0] != 0x51 || b[1]&0xc0 != 0x80 {
				t.Errorf("chunk %s is not in the neighborhood", ch.Address())
			}
			if !soc.Valid(ch) {
				t.Errorf("chunk %s is not a valid single owner chunk", ch.Address())
			}
		}
	})

	t.Run("near the origin", func(t *testing.T) {
		chunks := makeChunks(g, Load{Kind: LoadNearOrigin, Chunks: 6, ProximityOffset: 1})
		if len(chunks) != 6 {
			t.Fatalf("%d chunks, want 6", len(chunks))
		}
		origin := g.Nodes[g.Origin].Addr
		for i, ch := range chunks {
			got := int(swarm.Proximity(ch.Address().Bytes(), origin.Bytes()))
			if want := int(g.Params.Radius) - 1 - i%3 + 1; got != want {
				t.Errorf("chunk %d has proximity %d to the origin, want %d", i, got, want)
			}
		}
	})
}
