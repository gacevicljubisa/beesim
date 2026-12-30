package network

// The kinds of random choices that are a hash. The hash takes the seed, the
// number of the kind, and the nodes or the neighborhood that the choice is
// about. Such a choice does not depend on the order of the calls, and a new
// kind does not change the others. The numbers must not change: a result is
// compared with earlier results of the same seed.
//
// Two kinds of hash are different:
//
//   - drawStall and drawReset also take the number of the stream among the
//     streams from one node to the other. How many streams a pair opens, and
//     when, depends on the run, so two runs with the same seed can differ when
//     the run is not deterministic.
//   - drawMissingPeer takes the start of the address of the node, not the seed.
//
// The keys of the nodes and the links between them are not hashes: NewGraph
// draws them from one random source, made from the seed.
const (
	drawHealthy       = 3  // a node sees one of its peers as healthy
	drawLatency       = 4  // latency of the link between two nodes
	drawStall         = 5  // a stream to a node gets no answer
	drawTransition    = 9  // the time at which a node moves to the new radius
	drawMissingPeer   = 12 // a node with a fault misses one of its peers
	drawReset         = 13 // a stream ends with an error
	drawDeadHood      = 21 // the nodes of a neighborhood answer no stream
	drawOriginMissing = 40 // the origin misses one of its peers
	drawGroupOrder    = 50 // the order in which the nodes go to the node groups
)

// mix hashes its arguments to one number.
func mix(vs ...uint64) uint64 {
	h := uint64(0x9e3779b97f4a7c15)
	for _, v := range vs {
		h ^= v
		h *= 0xbf58476d1ce4e5b9
		h ^= h >> 31
		h *= 0x94d049bb133111eb
		h ^= h >> 29
	}
	return h
}

// unit hashes its arguments to a number in [0, 1).
func unit(vs ...uint64) float64 { return float64(mix(vs...)>>11) / float64(1<<53) }
