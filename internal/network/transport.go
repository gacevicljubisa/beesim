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

// Hooks are called by the network. A nil hook is not called.
type Hooks struct {
	// FirstMessage gets the first message that the opener of a stream writes.
	FirstMessage func(from, to int, protocol, stream string, msg []byte)
}

// Net connects the nodes of a graph: a new stream goes to the handler that
// the node at the other end registered for the protocol and the stream. They
// are found by name; the protocol version is not looked at.
type Net struct {
	g        *Graph
	hooks    Hooks
	handlers []map[string]streamHandlers // node -> protocol name -> handlers
	mu       sync.Mutex
	streams  int64
	// opened is the number of streams from one node to another, by {from, to}
	opened map[[2]int]int64
	begin  time.Time
	// extra is added to the latency of a link by the node at either end of it.
	extra []time.Duration
	// stall is the share of the streams to a node that get no answer.
	stall []float64

	slowOnce  sync.Once
	unhealthy map[[2]int]bool

	stop atomic.Bool
}

// streamHandlers are the handlers of one protocol, by the name of the stream.
type streamHandlers map[string]p2p.HandlerFunc

// NewNet returns the network of the graph. No node has a handler yet.
func NewNet(g *Graph, hooks Hooks) *Net {
	n := &Net{
		g:        g,
		hooks:    hooks,
		handlers: make([]map[string]streamHandlers, len(g.Nodes)),
		extra:    make([]time.Duration, len(g.Nodes)),
		stall:    make([]float64, len(g.Nodes)),
		opened:   make(map[[2]int]int64),
	}
	for i := range g.Nodes {
		if grp := g.group(i); grp != nil {
			n.extra[i], n.stall[i] = grp.ExtraLatency, grp.StallShare
		}
	}
	return n
}

// Handle registers every stream of the protocol for the node. A second call for
// the same node and protocol replaces the first one, with all of its streams.
// Call it before the first stream opens.
func (n *Net) Handle(node int, spec p2p.ProtocolSpec) {
	if n.handlers[node] == nil {
		n.handlers[node] = make(map[string]streamHandlers)
	}
	streams := make(streamHandlers, len(spec.StreamSpecs))
	for _, s := range spec.StreamSpecs {
		streams[s.Name] = s.Handler
	}
	n.handlers[node][spec.Name] = streams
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
	lat := minLatency + time.Duration(mix(uint64(n.g.Params.Seed), drawLatency, uint64(a), uint64(b))%span)
	lat += n.extra[from] + n.extra[to]
	slow := n.g.Params.UnhealthyLatency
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

type streamer struct {
	net  *Net
	from int
}

var _ p2p.StreamerDisconnecter = (*streamer)(nil)

func (s *streamer) NewStream(_ context.Context, address swarm.Address, _ p2p.Headers, protocol, _, streamName string) (p2p.Stream, error) {
	var (
		n = s.net
		g = n.g
	)
	if n.stop.Load() {
		return nil, errors.New("network: run stopped")
	}
	to, ok := g.indexOf(address)
	var handler p2p.HandlerFunc
	if ok {
		handler = n.handlers[to][protocol][streamName]
	}
	if handler == nil {
		return nil, fmt.Errorf("network: no handler for %s/%s at %s", protocol, streamName, address)
	}
	n.mu.Lock()
	n.streams++
	pair := [2]int{s.from, to}
	n.opened[pair]++
	count := n.opened[pair]
	n.mu.Unlock()
	stalled, err := n.streamFault(s.from, to, count)
	if err != nil {
		return nil, err
	}

	c2s, s2c := newQueue(), newQueue()
	lat := n.latency(s.from, to)
	server := &stream{in: c2s, out: s2c, latency: lat}
	if stalled {
		// no answer: the stream stays open until the caller gives up
		go func() {
			time.Sleep(time.Minute)
			_ = server.Close()
		}()
		return &stream{in: s2c, out: c2s, latency: lat}, nil
	}
	peer := p2p.Peer{Address: g.Nodes[s.from].Addr, FullNode: g.IsFullNode(s.from)}
	go func() {
		_ = handler(context.Background(), peer, server)
		_ = server.Close()
	}()
	client := &stream{in: s2c, out: c2s, latency: lat}
	if f := n.hooks.FirstMessage; f != nil {
		from := s.from
		client.seen = func(msg []byte) { f(from, to, protocol, streamName, msg) }
	}
	return client, nil
}

// streamFault decides whether a new stream has a fault. count is the number of
// the stream between the two nodes in this direction, so the streams of other
// nodes do not change it. An error means that the stream does not open. Before
// it returns an error, streamFault sleeps for the time that the caller waits
// for that error. A stalled stream opens, but gets no answer.
func (n *Net) streamFault(from, to int, count int64) (stalled bool, err error) {
	var (
		p    = n.g.Params
		draw = func(kind uint64) float64 {
			return unit(uint64(p.Seed), kind, uint64(from), uint64(to), uint64(count))
		}
	)
	if n.g.dead(to) {
		time.Sleep(n.latency(from, to))
		return false, errors.New("network: node does not answer")
	}
	if p.StreamResetShare > 0 && draw(drawReset) < p.StreamResetShare {
		time.Sleep(n.latency(from, to))
		return false, errors.New("network: stream reset")
	}
	if n.g.IsOrigin(from) && p.Origin.OutageUntil > 0 {
		if age := time.Since(n.begin); age >= p.Origin.OutageFrom && age < p.Origin.OutageUntil {
			time.Sleep(2*time.Second + n.latency(from, to))
			return false, errors.New("network: origin has no network")
		}
	}
	return draw(drawStall) < n.stall[to], nil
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
	written, err := s.out.Write(p)
	if err == nil && s.seen != nil {
		s.first = append(s.first, p[:written]...)
		size, n := binary.Uvarint(s.first)
		switch {
		case n < 0:
			s.seen, s.first = nil, nil
		case n > 0 && uint64(len(s.first)-n) >= size:
			s.seen(s.first[n : n+int(size)])
			s.seen, s.first = nil, nil
		}
	}
	return written, err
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
