package pushsync

import (
	"fmt"
	"sort"
	"sync"

	"github.com/ethersphere/bee/v2/pkg/pushsync/pb"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/gacevicljubisa/beesim/internal/network"
)

// observer counts the deliveries: the first message that a node writes to a
// new pushsync stream. It sees them in the network, so it works for the
// pushsync code of every Bee version.
type observer struct {
	mu         sync.Mutex
	origin     int
	fromOrigin int
	received   map[int]map[string]int // node -> chunk -> deliveries that did not come from the origin
	// limit: when one node got one chunk this many times, the observer calls
	// stop. 0 is no limit.
	limit int
	stop  func()
	// set when the limit was reached
	limitReached bool
	limitChunk   swarm.Address
	links        map[string]map[[2]int]int // chunk -> (from, to) -> deliveries; kept only with a limit
}

func newObserver(origin, limit int, stop func()) *observer {
	return &observer{
		origin: origin, limit: limit, stop: stop,
		received: make(map[int]map[string]int), links: make(map[string]map[[2]int]int),
	}
}

// message is the FirstMessage hook of the network.
func (o *observer) message(from, to int, _, _ string, msg []byte) {
	var d pb.Delivery
	if err := d.Unmarshal(msg); err != nil {
		return
	}
	o.deliver(from, to, swarm.NewAddress(d.Address))
}

func (o *observer) deliver(from, to int, chunk swarm.Address) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if from == o.origin {
		o.fromOrigin++
		return
	}
	m := o.received[to]
	if m == nil {
		m = make(map[string]int)
		o.received[to] = m
	}
	key := chunk.ByteString()
	m[key]++
	if o.limit <= 0 {
		return
	}
	l := o.links[key]
	if l == nil {
		l = make(map[[2]int]int)
		o.links[key] = l
	}
	l[[2]int{from, to}]++
	if m[key] == o.limit {
		if !o.limitReached {
			o.limitChunk = chunk.Clone()
		}
		o.limitReached = true
		o.stop()
	}
}

// counts returns the deliveries from the origin, the deliveries between full
// nodes (all of them, the repeated ones, and the highest number of times one
// node got one chunk), and whether the stop limit was reached.
func (o *observer) counts() (fromOrigin, total, repeated, maxSame int, limitReached bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, m := range o.received {
		for _, k := range m {
			total += k
			repeated += k - 1
			maxSame = max(maxSame, k)
		}
	}
	return o.fromOrigin, total, repeated, maxSame, o.limitReached
}

// limitPath lists the ten links that carried the chunk of the limit most often.
func (o *observer) limitPath(g *network.Graph) []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	type link struct {
		nodes [2]int
		count int
	}
	var links []link
	for k, v := range o.links[o.limitChunk.ByteString()] {
		links = append(links, link{k, v})
	}
	sort.Slice(links, func(a, b int) bool { return links[a].count > links[b].count })
	node := func(i int) string {
		n := g.Nodes[i]
		s := fmt.Sprintf("%s(po %d, %s", n.Addr.String()[:6], swarm.Proximity(n.Addr.Bytes(), o.limitChunk.Bytes()), n.Version)
		if n.Private {
			s += ", not public"
		}
		return s + ")"
	}
	out := []string{fmt.Sprintf("links that carried chunk %s most often:", o.limitChunk.String()[:8])}
	for i, l := range links {
		if i == 10 {
			break
		}
		out = append(out, fmt.Sprintf("%s -> %s: %d", node(l.nodes[0]), node(l.nodes[1]), l.count))
	}
	return out
}
