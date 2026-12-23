package pushsync

import (
	"time"

	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/gacevicljubisa/beesim/internal/network"
	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/simtest"
)

// metricPrefix is the start of the names of the metrics that pushsync exports.
const metricPrefix = "bee_pushsync_"

// settleTime is how long the run goes on after the upload. Pushes that lost
// against a faster one are still in flight then, and a stream without an
// answer stays open for a minute.
const settleTime = 3 * time.Minute

// Simulation is one run: one network, one upload.
type Simulation struct {
	cfg    Config
	graph  *network.Graph
	chunks []swarm.Chunk

	// what Run measured
	credit       *network.Credit
	stores       []*network.Store
	outcomes     *outcomes
	observer     *observer
	uploadTime   time.Duration
	streams      int64
	originMetric result.Metrics
	groupMetric  []result.Metrics
}

// New builds the network and the chunks of a run. This takes real time, so
// call it outside of the synctest bubble.
func New(cfg Config) (*Simulation, error) {
	if err := checkVersions(cfg.Network); err != nil {
		return nil, err
	}
	g := network.NewGraph(cfg.Network)
	return &Simulation{cfg: cfg, graph: g, chunks: makeChunks(g, cfg.Load)}, nil
}

// Run uploads the chunks from the origin. It must be called inside a synctest
// bubble: every wait of the nodes then takes network time, not real time.
func (s *Simulation) Run() {
	g := s.graph

	// 1. The observer sees every delivery; the stop rule can end the run.
	// It is made before the network that calls it, and stops that network.
	var net *network.Net
	s.observer = newObserver(g.Origin, s.cfg.Stop.SameChunkSameNode, func() { net.Stop() })

	// 2. The network, and one pushsync instance for every node.
	net = network.NewNet(g, network.Hooks{FirstMessage: s.observer.message})
	s.credit = network.NewCredit(g)
	nodes, stores := buildNodes(g, net, s.credit)
	s.stores = stores

	net.Start()
	begin := time.Now()
	// The run can end before the stop time: the wait for it must end with the
	// run, or the bubble has a goroutine left.
	ended := make(chan struct{})
	defer close(ended)
	if limit := s.cfg.Stop.NetworkTime; limit > 0 {
		go func() {
			select {
			case <-time.After(limit):
				net.Stop()
			case <-ended:
			}
		}()
	}

	// 3. The upload.
	duringOutage := g.Params.Origin.OutageUntil > 0
	s.outcomes = upload(nodes[g.Origin], s.chunks, duringOutage, net.Stopped)
	s.uploadTime = time.Since(begin)

	// 4. Wait for the pushes that are still in flight, then read the
	// counters: the metrics that the pushsync code of every node exports.
	time.Sleep(settleTime)
	s.streams = net.Streams()
	s.originMetric = make(result.Metrics)
	s.groupMetric = make([]result.Metrics, len(g.Params.Groups))
	for i := range s.groupMetric {
		s.groupMetric[i] = make(result.Metrics)
	}
	for i, node := range nodes {
		into := s.originMetric
		if !g.IsOrigin(i) {
			into = s.groupMetric[g.Nodes[i].Group]
		}
		simtest.AddMetrics(into, metricPrefix, node.Metrics())
	}
	for _, node := range nodes {
		_ = node.Close()
	}
}
