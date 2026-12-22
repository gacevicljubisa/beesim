package pushsync

import (
	"time"

	"github.com/gacevicljubisa/beesim/network"
	"github.com/gacevicljubisa/beesim/scenario"
)

// Config is one run: a network, a load and a stop rule.
type Config struct {
	Network network.Params
	Load    network.Load
	Stop    Stop
}

// Stop ends a run that does not end by itself.
type Stop struct {
	// NetworkTime: no new stream opens after this time.
	NetworkTime time.Duration
	// SameChunkSameNode: the run stops when one node got one chunk this many
	// times from other nodes.
	SameChunkSameNode int
}

// ConfigFromScenario turns a scenario file and one of its seeds into the
// parameters of a run. This is the only place that reads the scenario.
func ConfigFromScenario(sc *scenario.Scenario, seed int64) Config {
	var (
		n = sc.Network
		m = sc.Model
	)
	p := network.Params{
		Seed:   seed,
		Radius: n.Radius,
		Origin: network.Origin{
			Version:           n.Origin.Version,
			FullNode:          n.Origin.FullNode,
			OverlayPrefix:     n.Origin.OverlayPrefix,
			MissingPeersShare: n.Origin.MissingPeersShare,
			RadiusChange:      n.Origin.RadiusChange,
		},
		HealthyShare:          m.HealthyShare,
		UnhealthyLatency:      m.UnhealthyLatency,
		RadiusTransition:      n.RadiusTransition,
		StreamResetShare:      m.StreamResetShare,
		DeadNeighborhoodShare: m.DeadNeighborhoodShare,
		DeadPrefix:            m.DeadPrefix,
		Credit:                network.CreditParams{Threshold: m.CreditThreshold, RefreshRate: m.CreditRefreshRate},
	}
	if m.Credit == network.CreditDiscrete || m.Credit == network.CreditContinuous {
		p.Credit.Mode = m.Credit
	}
	if o := n.Origin.Outage; o != nil {
		p.Origin.OutageFrom, p.Origin.OutageUntil = o.From, o.Until
	}
	for _, g := range n.NodeGroups {
		grp := network.Group{
			Name: g.Name, Count: g.Count, Version: g.Version,
			Radius: n.Radius, Reachable: true,
			ExtraLatency: g.ExtraLatency, StallShare: g.StallShare,
		}
		if g.Radius != nil {
			grp.Radius = *g.Radius
		}
		if g.Reachable != nil {
			grp.Reachable = *g.Reachable
		}
		// a node sees itself as its peers see it, unless the scenario says otherwise
		grp.Public = grp.Reachable
		if g.Public != nil {
			grp.Public = *g.Public
		}
		if f := g.Fault; f != nil {
			grp.Fault = &network.Fault{Kind: f.Kind, Until: f.Until, MissingShare: f.MissingShare}
		}
		p.Groups = append(p.Groups, grp)
	}
	return Config{
		Network: p,
		Load:    network.Load{Kind: sc.Load.Kind, Chunks: sc.Load.Chunks, ProximityOffset: sc.Load.ProximityOffset},
		Stop:    Stop{NetworkTime: sc.Stop.NetworkTime, SameChunkSameNode: sc.Stop.SameChunkSameNode},
	}
}
