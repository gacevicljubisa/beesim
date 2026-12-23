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

// Graph is the network of one run: the nodes and their peer tables. The full
// nodes have the indexes 0 to Origin-1; the origin is the last node.
type Graph struct {
	Params Params
	Nodes  []Node
	Origin int

	index map[string]int // address -> index of the node
	peers [][]peer       // of every node, sorted by proximity order, shallow first
}

// Node is one node of the graph.
type Node struct {
	Key     []byte // private key
	Addr    swarm.Address
	Version string // name of its Bee version
	Group   int    // index of its node group; -1 for the origin
	Radius  uint8  // storage radius
	Private bool   // the node takes itself for not reachable
	hidden  bool   // its peers do not take it for reachable
}

// peer is one entry of a peer table.
type peer struct {
	idx       int
	addr      swarm.Address
	po        uint8
	healthy   bool
	reachable bool
}

// NewGraph builds the network of the parameters. Every neighborhood has at
// least one full node. The steps draw from one random source, one after the
// other: a change of the order of the draws gives other networks.
func NewGraph(p Params) *Graph {
	g := &Graph{Params: p, Origin: p.Nodes(), index: make(map[string]int)}
	rng := rand.New(rand.NewSource(p.Seed))
	g.placeNodes(rng)
	g.buildPeerTables(g.linkPeers(rng))
	return g
}

// placeNodes draws the key of every node, and with it the address, and gives
// the full nodes to the node groups.
func (g *Graph) placeNodes(rng *rand.Rand) {
	var (
		p       = g.Params
		groupOf = groupOrder(p)
		hoods   = make(map[string]bool) // the neighborhoods that have a node
	)
	for i := range g.Origin + 1 {
		key, addr := newKey(rng)
		for g.IsOrigin(i) && !strings.HasPrefix(addr.String(), p.Origin.OverlayPrefix) {
			key, addr = newKey(rng)
		}
		// the first nodes go to neighborhoods that have no node yet
		for len(hoods) < 1<<p.Radius && hoods[neighborhood(p.Radius, addr)] {
			key, addr = newKey(rng)
		}
		hoods[neighborhood(p.Radius, addr)] = true
		g.index[addr.ByteString()] = i
		if g.IsOrigin(i) {
			g.Nodes = append(g.Nodes, Node{Key: key, Addr: addr, Version: p.Origin.Version, Group: -1, Radius: p.Radius})
			continue
		}
		grp := p.Groups[groupOf[i]]
		g.Nodes = append(g.Nodes, Node{
			Key: key, Addr: addr, Version: grp.Version, Group: groupOf[i], Radius: grp.Radius,
			Private: !grp.Public, hidden: !grp.Reachable,
		})
	}
}

// newKey draws a private key and returns it with its overlay address.
func newKey(rng *rand.Rand) ([]byte, swarm.Address) {
	key := make([]byte, 32)
	rng.Read(key)
	pk := crypto.Secp256k1PrivateKeyFromBytes(key)
	addr, err := crypto.NewOverlayAddress(pk.PublicKey, NetworkID, make([]byte, 32))
	if err != nil {
		panic(err)
	}
	return key, addr
}

// links are the links between the nodes, before they become peer tables.
type links struct {
	origin int
	// of every node: its peers with their proximity order, and the number of
	// its peers in each bin
	peers    []map[int]uint8
	binCount [][swarm.MaxBins]int
}

func newLinks(nodes, origin int) *links {
	l := &links{origin: origin, peers: make([]map[int]uint8, nodes), binCount: make([][swarm.MaxBins]int, nodes)}
	for i := range l.peers {
		l.peers[i] = make(map[int]uint8)
	}
	return l
}

// add makes j a peer of i, and i a peer of j unless i is the origin.
func (l *links) add(i, j int, po uint8) {
	if _, ok := l.peers[i][j]; ok {
		return
	}
	l.peers[i][j] = po
	l.binCount[i][po]++
	if i != l.origin {
		l.peers[j][i] = po
		l.binCount[j][po]++
	}
}

// linkPeers links the nodes in the way kademlia does: a node holds every node
// at or above its depth, and in each bin below it one peer per balanced slot,
// as long as the bin of the other side has room. Links are symmetric between
// full nodes. The origin holds peers; no node holds it.
func (g *Graph) linkPeers(rng *rand.Rand) *links {
	l := newLinks(len(g.Nodes), g.Origin)
	for range 3 {
		for _, i := range rng.Perm(len(g.Nodes)) {
			bins := g.fullNodesByBin(i)
			depth := 0
			for depth < len(bins) && len(bins[depth]) >= saturation {
				depth++
			}
			for bin, candidates := range bins {
				if bin < depth {
					g.linkBalanced(l, i, bin, candidates, rng)
					continue
				}
				for _, j := range candidates {
					l.add(i, j, uint8(bin))
				}
			}
		}
	}
	return l
}

// fullNodesByBin returns the full nodes other than i, by their proximity
// order to node i.
func (g *Graph) fullNodesByBin(i int) [swarm.MaxBins][]int {
	var bins [swarm.MaxBins][]int
	for j := range g.Origin {
		if j == i {
			continue
		}
		po := swarm.Proximity(g.Nodes[i].Addr.Bytes(), g.Nodes[j].Addr.Bytes())
		bins[po] = append(bins[po], j)
	}
	return bins
}

// linkBalanced links node i to one candidate for every balanced slot of the
// bin that has no peer yet. It takes the candidates in a random order.
func (g *Graph) linkBalanced(l *links, i, bin int, candidates []int, rng *rand.Rand) {
	var taken [1 << suffixBits]bool
	for j, po := range l.peers[i] {
		if int(po) == bin {
			taken[slot(g.Nodes[j].Addr.Bytes(), bin)] = true
		}
	}
	rng.Shuffle(len(candidates), func(a, b int) { candidates[a], candidates[b] = candidates[b], candidates[a] })
	for _, j := range candidates {
		s := slot(g.Nodes[j].Addr.Bytes(), bin)
		// a full node keeps light nodes outside of its bins
		if taken[s] || (!g.IsOrigin(i) && l.binCount[j][bin] >= overSaturation) {
			continue
		}
		taken[s] = true
		l.add(i, j, uint8(bin))
	}
}

// buildPeerTables turns the links into the sorted peer table of every node.
func (g *Graph) buildPeerTables(l *links) {
	seed := uint64(g.Params.Seed)
	g.peers = make([][]peer, len(g.Nodes))
	for i := range g.Nodes {
		var table []peer
		for j, po := range l.peers[i] {
			if g.IsOrigin(i) && g.originMisses(j, po) {
				continue
			}
			table = append(table, peer{
				idx: j, addr: g.Nodes[j].Addr, po: po,
				healthy:   unit(seed, drawHealthy, uint64(i), uint64(j)) < g.Params.HealthyShare,
				reachable: !g.Nodes[j].hidden,
			})
		}
		sort.Slice(table, func(a, b int) bool {
			x, y := table[a], table[b]
			if x.po != y.po {
				return x.po < y.po
			}
			return x.idx < y.idx
		})
		g.peers[i] = table
	}
}

// originMisses reports whether the origin does not have node j as a peer
// because of Origin.MissingPeersShare. po is the proximity order of the two.
func (g *Graph) originMisses(j int, po uint8) bool {
	return po < g.Params.Radius &&
		unit(uint64(g.Params.Seed), drawOriginMissing, uint64(j)) < g.Params.Origin.MissingPeersShare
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

// indexOf returns the index of the node with the address.
func (g *Graph) indexOf(addr swarm.Address) (int, bool) {
	i, ok := g.index[addr.ByteString()]
	return i, ok
}

// IsOrigin reports whether node i is the origin.
func (g *Graph) IsOrigin(i int) bool { return i == g.Origin }

// IsFullNode reports whether node i is a full node: every node but a
// light-node origin.
func (g *Graph) IsFullNode(i int) bool {
	return !g.IsOrigin(i) || g.Params.Origin.FullNode
}

// group returns the node group of node i, or nil for the origin.
func (g *Graph) group(i int) *Group {
	if g.Nodes[i].Group < 0 {
		return nil
	}
	return &g.Params.Groups[g.Nodes[i].Group]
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
	if g.IsOrigin(i) {
		return false
	}
	if g.Params.DeadPrefix != "" && strings.HasPrefix(g.Nodes[i].Addr.String(), g.Params.DeadPrefix) {
		return true
	}
	if g.Params.DeadNeighborhoodShare <= 0 {
		return false
	}
	hood := binary.BigEndian.Uint32(g.Nodes[i].Addr.Bytes()[:4]) >> (32 - uint(g.Params.Radius))
	return unit(uint64(g.Params.Seed), drawDeadHood, uint64(hood)) < g.Params.DeadNeighborhoodShare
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
