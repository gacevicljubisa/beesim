package pushsync

import (
	"fmt"

	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/gacevicljubisa/beesim/result"
)

// Result returns what the run measured. The caller adds the name of the
// scenario, the seed and the times. docs/pushsync.md explains every value.
func (s *Simulation) Result() result.Result {
	var (
		g   = s.graph
		res = result.Result{
			Nodes:  g.P.Nodes(),
			Radius: g.P.Radius,
			Load:   s.cfg.Load.Kind,
			Chunks: len(s.chunks),
			Origin: result.Origin{
				Version:  g.P.Origin.Version,
				Bee:      versions[g.P.Origin.Version].Bee,
				FullNode: g.P.Origin.FullNode,
				Metrics:  s.originMetric,
			},
		}
	)
	for i, grp := range g.P.Groups {
		res.Groups = append(res.Groups, result.Group{
			Name: grp.Name, Nodes: grp.Count, Version: grp.Version, Bee: versions[grp.Version].Bee,
			Reachable: grp.Reachable, Public: grp.Public, Radius: grp.Radius,
			Metrics: s.groupMetric[i],
		})
	}

	// The reserves of the full nodes. A chunk is in its place when a full
	// node holds it and the proximity of that node to the chunk is at least
	// the radius of the network.
	var (
		puts   int64
		held   int
		placed = make(map[string]bool)
	)
	for i, st := range s.stores {
		if i == g.Origin {
			continue
		}
		puts += st.Puts()
		for _, key := range st.Addresses() {
			held++
			if swarm.Proximity(g.Addrs[i].Bytes(), []byte(key)) >= g.P.Radius {
				placed[key] = true
			}
		}
	}

	// The outcome of every chunk at the origin.
	var notSynced, notFinished, otherErrors, noCopy int
	for _, ch := range s.chunks {
		key := ch.Address().ByteString()
		switch out := s.outcomes.chunks[key]; {
		case out.notFinished:
			notFinished++
		case out.otherError != "":
			otherErrors++
		case out.notSynced:
			notSynced++
		case !out.selfStored && !placed[key]:
			noCopy++
		}
	}

	forwarded, repeated, maxSame := s.observer.counts()
	stopped := 0.0
	if s.observer.limitReached {
		stopped = 1
		res.Notes = s.observer.limitPath(g)
	}
	if notFinished > 0 {
		rule := fmt.Sprintf("the network time reached %s", s.cfg.Stop.NetworkTime)
		if s.observer.limitReached {
			rule = fmt.Sprintf("one node got one chunk %d times", s.cfg.Stop.SameChunkSameNode)
		}
		res.Stopped = fmt.Sprintf("%s, after %.1f s of network time; %d of %d chunks were not done", rule, s.uploadTime.Seconds(), notFinished, len(s.chunks))
	}
	n := float64(len(s.chunks))
	perChunk := func(v float64) float64 { return float64(int64(v/n*1000+0.5)) / 1000 }
	res.Measured = []result.Value{
		{Name: "not_synced", Value: float64(notSynced), Failure: true},
		{Name: "other_errors", Value: float64(otherErrors), Failure: true},
		{Name: "synced_no_copy_in_neighborhood", Value: float64(noCopy), Failure: true},
		{Name: "stopped_same_chunk_limit", Value: stopped, Failure: true},
		{Name: "not_finished", Value: float64(notFinished), Failure: true},
		{Name: "shallow_per_100", Value: perChunk(100 * s.originMetric.Total("shallow_receipt"))},
		{Name: "upload_seconds", Value: s.uploadTime.Seconds()},
		{Name: "origin_calls_over_5s", Value: float64(s.outcomes.callsOver5s)},
		{Name: "streams_per_chunk", Value: perChunk(float64(s.streams))},
		{Name: "from_origin_per_chunk", Value: perChunk(float64(s.observer.fromOrigin))},
		{Name: "forwarded_per_chunk", Value: perChunk(float64(forwarded))},
		{Name: "repeated_per_chunk", Value: perChunk(float64(repeated))},
		{Name: "same_chunk_same_node_max", Value: float64(maxSame)},
		{Name: "puts_per_chunk", Value: perChunk(float64(puts))},
		{Name: "holders_per_chunk", Value: perChunk(float64(held))},
		{Name: "credit_refused_per_chunk", Value: perChunk(float64(s.credit.Refused()))},
	}
	return res
}
