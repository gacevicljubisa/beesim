package network

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coreos/go-semver/semver"
	"github.com/ethersphere/bee/v2/pkg/p2p"
	"github.com/ethersphere/bee/v2/pkg/swarm"
)

// One-way latency of a link, fixed for a pair of nodes.
const (
	minLatency = 10 * time.Millisecond
	maxLatency = 50 * time.Millisecond
)

// Net connects the nodes of a graph: a new stream goes to the handler that
// the node at the other end registered for the protocol. Nodes are found by
// the name of the protocol only; the protocol version is not looked at.
type Net struct {
	g        *Graph
	handlers map[string][]p2p.HandlerFunc // protocol name -> handler of each node
	mu       sync.Mutex
	streams  int64
	begin    time.Time
	// extra is added to the latency of a link by the node at either end of it.
	extra []time.Duration
	// stall is the share of the streams to a node that get no answer.
	stall []float64

	slowOnce  sync.Once
	unhealthy map[[2]int]bool

	stop atomic.Bool

	// OnFirstMessage, when set, gets the first message that the opener of a
	// stream writes. Set it before the first stream opens.
	OnFirstMessage func(from, to int, protocol string, msg []byte)
}

// NewNet returns the network of the graph. No node has a handler yet.
func NewNet(g *Graph) *Net {
	n := &Net{
		g:        g,
		handlers: make(map[string][]p2p.HandlerFunc),
		extra:    make([]time.Duration, len(g.Addrs)),
		stall:    make([]float64, len(g.Addrs)),
	}
	for i := range g.Addrs {
		if grp := g.group(i); grp != nil {
			n.extra[i], n.stall[i] = grp.ExtraLatency, grp.StallShare
		}
	}
	return n
}

// Handle makes h the handler of the node for the streams of the protocol.
func (n *Net) Handle(protocol string, node int, h p2p.HandlerFunc) {
	if n.handlers[protocol] == nil {
		n.handlers[protocol] = make([]p2p.HandlerFunc, len(n.g.Addrs))
	}
	n.handlers[protocol][node] = h
}

// Streamer returns the view of one node on the network.
func (n *Net) Streamer(node int) p2p.StreamerDisconnecter {
	return &streamer{net: n, from: node}
}

// Start sets the start of the load. The outage of the origin is relative to it.
func (n *Net) Start() { n.begin = time.Now() }

// Stop makes every new stream end with an error. It ends a run that does not
// end by itself.
func (n *Net) Stop() { n.stop.Store(true) }

// Stopped reports whether Stop was called.
func (n *Net) Stopped() bool { return n.stop.Load() }

// Streams is the number of streams that the nodes opened.
func (n *Net) Streams() int64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.streams
}

func (n *Net) latency(from, to int) time.Duration {
	a, b := min(from, to), max(from, to)
	span := uint64(maxLatency - minLatency)
	lat := minLatency + time.Duration(mix(uint64(n.g.P.Seed), drawLatency, uint64(a), uint64(b))%span)
	lat += n.extra[from] + n.extra[to]
	slow := n.g.P.UnhealthyLatency
	if slow == 0 {
		return lat
	}
	n.slowOnce.Do(func() {
		n.unhealthy = make(map[[2]int]bool)
		for i, peers := range n.g.peers {
			for _, p := range peers {
				if !p.healthy {
					n.unhealthy[[2]int{i, p.idx}] = true
				}
			}
		}
	})
	if n.unhealthy[[2]int{from, to}] {
		lat += slow
	}
	return lat
}

// streamer is the view of one node on the network.
type streamer struct {
	net  *Net
	from int
}

var _ p2p.StreamerDisconnecter = (*streamer)(nil)

func (s *streamer) NewStream(_ context.Context, address swarm.Address, _ p2p.Headers, protocol, _, _ string) (p2p.Stream, error) {
	var (
		n = s.net
		g = n.g
	)
	if n.stop.Load() {
		return nil, errors.New("network: run stopped")
	}
	to, ok := g.IndexOf(address)
	if !ok || n.handlers[protocol] == nil || n.handlers[protocol][to] == nil {
		return nil, fmt.Errorf("network: no handler for %s at %s", protocol, address)
	}
	n.mu.Lock()
	n.streams++
	count := n.streams
	n.mu.Unlock()
	if g.dead(to) {
		time.Sleep(n.latency(s.from, to))
		return nil, errors.New("network: node does not answer")
	}
	if reset := g.P.StreamResetShare; reset > 0 && unit(uint64(g.P.Seed), drawReset, uint64(s.from), uint64(to), uint64(count)) < reset {
		time.Sleep(n.latency(s.from, to))
		return nil, errors.New("network: stream reset")
	}
	if o := g.P.Origin; o.OutageUntil > 0 && s.from == g.Origin {
		if age := time.Since(n.begin); age >= o.OutageFrom && age < o.OutageUntil {
			time.Sleep(2*time.Second + n.latency(s.from, to))
			return nil, errors.New("network: origin has no network")
		}
	}

	c2s, s2c := newQueue(), newQueue()
	lat := n.latency(s.from, to)
	server := &stream{in: c2s, out: s2c, latency: lat}
	if unit(uint64(g.P.Seed), drawStall, uint64(s.from), uint64(to), uint64(count)) < n.stall[to] {
		// no answer: the stream stays open until the caller gives up
		go func() {
			time.Sleep(time.Minute)
			_ = server.Close()
		}()
		return &stream{in: s2c, out: c2s, latency: lat}, nil
	}
	handler := n.handlers[protocol][to]
	peer := p2p.Peer{Address: g.Addrs[s.from], FullNode: s.from != g.Origin || g.P.Origin.FullNode}
	go func() {
		_ = handler(context.Background(), peer, server)
		_ = server.Close()
	}()
	client := &stream{in: s2c, out: c2s, latency: lat}
	if f := n.OnFirstMessage; f != nil {
		from := s.from
		client.seen = func(msg []byte) { f(from, to, protocol, msg) }
	}
	return client, nil
}

func (s *streamer) Disconnect(swarm.Address, string) error               { return nil }
func (s *streamer) Blocklist(swarm.Address, time.Duration, string) error { return nil }
func (s *streamer) NetworkStatus() p2p.NetworkStatus                     { return p2p.NetworkStatusAvailable }

// stream is one end of a stream in memory. A write takes the latency of the
// link.
type stream struct {
	in, out *queue
	latency time.Duration
	// first collects the first message of this end and gives it to seen.
	// Messages have their length in front, as a varint.
	first []byte
	seen  func(msg []byte)
}

func (s *stream) Read(p []byte) (int, error) { return s.in.Read(p) }

func (s *stream) Write(p []byte) (int, error) {
	time.Sleep(s.latency)
	if s.seen != nil {
		s.first = append(s.first, p...)
		if size, n := binary.Uvarint(s.first); n > 0 && uint64(len(s.first)-n) >= size {
			s.seen(s.first[n : n+int(size)])
			s.seen, s.first = nil, nil
		}
	}
	return s.out.Write(p)
}

func (s *stream) Close() error {
	s.in.Close()
	s.out.Close()
	return nil
}
func (s *stream) FullClose() error                  { return s.Close() }
func (s *stream) Reset() error                      { return s.Close() }
func (s *stream) Headers() p2p.Headers              { return nil }
func (s *stream) ResponseHeaders() p2p.Headers      { return nil }
func (s *stream) Version() (*semver.Version, error) { return nil, nil }

// queue is one direction of a stream: writes never block, reads block until
// there is data or the queue is closed.
type queue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	buf    bytes.Buffer
	closed bool
}

func newQueue() *queue {
	q := &queue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *queue) Write(p []byte) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return 0, io.ErrClosedPipe
	}
	q.cond.Broadcast()
	return q.buf.Write(p)
}

func (q *queue) Read(p []byte) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for q.buf.Len() == 0 && !q.closed {
		q.cond.Wait()
	}
	if q.buf.Len() == 0 {
		return 0, io.EOF
	}
	return q.buf.Read(p)
}

func (q *queue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
	q.cond.Broadcast()
}
