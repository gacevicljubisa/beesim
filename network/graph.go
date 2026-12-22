package network

import (
	"encoding/binary"
	"math/rand"
	"sort"
	"strings"

	"github.com/ethersphere/bee/v2/pkg/crypto"
	"github.com/ethersphere/bee/v2/pkg/swarm"
)

const (
	// NetworkID is the network id of the overlay addresses.
	NetworkID = 1

	// Constants of kademlia that shape a peer table.
	saturation     = 8  // a bin with fewer peers than this sets the depth
	overSaturation = 18 // a bin does not take more peers than this
	suffixBits     = 4  // 16 balanced slots in a bin
)

// Graph is the network of one run: the nodes, their groups and their peer
// tables. The full nodes have the indexes 0 to Origin-1; the origin is the
// last node.
type Graph struct {
	P Params
	// Keys and Addrs are the private key and the overlay address of every node.
	Keys   [][]byte
	Addrs  []swarm.Address
	Origin int

	// For every node: the name of its Bee version, the index of its node
	// group (-1 for the origin), its storage radius, and whether it takes
	// itself for not reachable.
	Version []string
	Group   []int
	Radius  []uint8
	Private []bool

	hidden []bool // the peers of the node do not take it for reachable
	index  map[string]int
	peers  [][]peer // of every node, sorted by proximity order, shallow first
}

// peer is one entry of a peer table.
type peer struct {
	idx       int
	addr      swarm.Address
	po        uint8
	healthy   bool
	reachable bool
}

// NewGraph builds the peer tables in the way kademlia does: a node holds
// every node at or above its depth, and in each bin below it one peer per
// balanced slot, as long as the bin of the other side has room. Links are
// symmetric between full nodes. The origin holds peers; no node holds it.
// Every neighborhood has at least one full node.
func NewGraph(p Params) *Graph {
	var (
		rng     = rand.New(rand.NewSource(p.Seed))
		full    = p.Nodes()
		n       = full + 1
		g       = &Graph{P: p, Origin: full, index: make(map[string]int, n)}
		groupOf = groupOrder(p)
		nonce   = make([]byte, 32)
	)
	newKey := func() ([]byte, swarm.Address) {
		key := make([]byte, 32)
		rng.Read(key)
		pk := crypto.Secp256k1PrivateKeyFromBytes(key)
		addr, err := crypto.NewOverlayAddress(pk.PublicKey, NetworkID, nonce)
		if err != nil {
			panic(err)
		}
		return key, addr
	}
	hoods := make(map[string]bool)
	for i := range n {
		key, addr := newKey()
		for i == g.Origin && !strings.HasPrefix(addr.String(), p.Origin.OverlayPrefix) {
			key, addr = newKey()
		}
		// the first nodes go to neighborhoods that have no node yet
		for len(hoods) < 1<<p.Radius && hoods[neighborhood(p.Radius, addr)] {
			key, addr = newKey()
		}
		hoods[neighborhood(p.Radius, addr)] = true
		g.Keys = append(g.Keys, key)
		g.Addrs = append(g.Addrs, addr)
		g.index[addr.ByteString()] = i
		if i == g.Origin {
			g.Version, g.Group, g.Radius = append(g.Version, p.Origin.Version), append(g.Group, -1), append(g.Radius, p.Radius)
			g.Private, g.hidden = append(g.Private, false), append(g.hidden, false)
			continue
		}
		grp := p.Groups[groupOf[i]]
		g.Version, g.Group, g.Radius = append(g.Version, grp.Version), append(g.Group, groupOf[i]), append(g.Radius, grp.Radius)
		g.Private, g.hidden = append(g.Private, !grp.Public), append(g.hidden, !grp.Reachable)
	}

	adj := make([]map[int]uint8, n)
	binCount := make([][swarm.MaxBins]int, n)
	for i := range adj {
		adj[i] = make(map[int]uint8)
	}
	link := func(i, j int, po uint8) {
		if _, ok := adj[i][j]; ok {
			return
		}
		adj[i][j] = po
		binCount[i][po]++
		if i != g.Origin {
			adj[j][i] = po
			binCount[j][po]++
		}
	}

	for range 3 {
		for _, i := range rng.Perm(n) {
			var byBin [swarm.MaxBins][]int
			for j := range full {
				if j == i {
					continue
				}
				po := swarm.Proximity(g.Addrs[i].Bytes(), g.Addrs[j].Bytes())
				byBin[po] = append(byBin[po], j)
			}
			depth := 0
			for depth < len(byBin) && len(byBin[depth]) >= saturation {
				depth++
			}
			for b, cands := range byBin {
				if b >= depth {
					for _, j := range cands {
						link(i, j, uint8(b))
					}
					continue
				}
				var taken [1 << suffixBits]bool
				for j, po := range adj[i] {
					if int(po) == b {
						taken[slot(g.Addrs[j].Bytes(), b)] = true
					}
				}
				rng.Shuffle(len(cands), func(a, c int) { cands[a], cands[c] = cands[c], cands[a] })
				for _, j := range cands {
					s := slot(g.Addrs[j].Bytes(), b)
					// a full node keeps light nodes outside of its bins
					if taken[s] || (i != g.Origin && binCount[j][b] >= overSaturation) {
						continue
					}
					taken[s] = true
					link(i, j, uint8(b))
				}
			}
		}
	}

	g.peers = make([][]peer, n)
	for i := range adj {
		for j, po := range adj[i] {
			if i == g.Origin && int(po) < int(p.Radius) && unit(uint64(p.Seed), drawOriginMissing, uint64(j)) < p.Origin.MissingPeersShare {
				continue
			}
			h := unit(uint64(p.Seed), drawHealthy, uint64(i), uint64(j))
			g.peers[i] = append(g.peers[i], peer{idx: j, addr: g.Addrs[j], po: po, healthy: h < p.HealthyShare, reachable: !g.hidden[j]})
		}
		sort.Slice(g.peers[i], func(a, b int) bool {
			x, y := g.peers[i][a], g.peers[i][b]
			if x.po != y.po {
				return x.po < y.po
			}
			return x.idx < y.idx
		})
	}
	return g
}

// groupOrder returns the index of the node group of every full node. The
// nodes are taken in an order that depends only on the seed, so a group is
// spread over the whole address space. The first group gets the first nodes
// of that order, the second group the next ones: when a group is split in
// two in its place of the list, every node keeps its address and its peers.
func groupOrder(p Params) []int {
	order := make([]int, p.Nodes())
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool {
		return mix(uint64(p.Seed), drawGroupOrder, uint64(order[a])) < mix(uint64(p.Seed), drawGroupOrder, uint64(order[b]))
	})
	of := make([]int, len(order))
	k := 0
	for gi, grp := range p.Groups {
		for range grp.Count {
			of[order[k]] = gi
			k++
		}
	}
	return of
}

// IndexOf returns the index of the node with the address.
func (g *Graph) IndexOf(addr swarm.Address) (int, bool) {
	i, ok := g.index[addr.ByteString()]
	return i, ok
}

// group returns the node group of node i, or nil for the origin.
func (g *Graph) group(i int) *Group {
	if g.Group[i] < 0 {
		return nil
	}
	return &g.P.Groups[g.Group[i]]
}

// fault returns the fault of the group of node i, or nil.
func (g *Graph) fault(i int) *Fault {
	if grp := g.group(i); grp != nil {
		return grp.Fault
	}
	return nil
}

// dead reports whether node i answers no stream.
func (g *Graph) dead(i int) bool {
	if i == g.Origin {
		return false
	}
	if g.P.DeadPrefix != "" && strings.HasPrefix(g.Addrs[i].String(), g.P.DeadPrefix) {
		return true
	}
	if g.P.DeadNeighborhoodShare <= 0 {
		return false
	}
	hood := binary.BigEndian.Uint32(g.Addrs[i].Bytes()[:4]) >> (32 - uint(g.P.Radius))
	return unit(uint64(g.P.Seed), drawDeadHood, uint64(hood)) < g.P.DeadNeighborhoodShare
}

func addrBit(a []byte, k int) int { return int(a[k/8]>>(7-k%8)) & 1 }

// slot returns the balanced slot of the address in bin b: the suffixBits bits
// that follow bit b.
func slot(a []byte, b int) int {
	s := 0
	for k := b + 1; k <= b+suffixBits; k++ {
		s = s<<1 | addrBit(a, k)
	}
	return s
}

// neighborhood returns the first rad bits of the address.
func neighborhood(rad uint8, addr swarm.Address) string {
	b := append([]byte{}, addr.Bytes()[:rad/8+1]...)
	b[rad/8] &= 0xff << (8 - rad%8)
	return string(b)
}
