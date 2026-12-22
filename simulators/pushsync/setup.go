package pushsync

import (
	"strconv"
	"time"

	"github.com/gacevicljubisa/beesim/internal/network"
	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// setup returns the settings of a run by name, apart from the Bee versions.
// Two runs are comparable when the first four are the same. A new setting gets
// a new name: a change to the text of a value makes old results files differ
// from new ones. The reader of old files writes the same names
// (internal/result/v1.go).
//
// A setting that is added later must not be MustMatch. The results files that
// exist do not have its name, so compare would refuse every one of them as the
// baseline.
func setup(cfg Config) []result.Field {
	p := cfg.Network
	return []result.Field{
		{Name: "full-nodes", Value: strconv.Itoa(p.Nodes()), MustMatch: true},
		{Name: "radius", Value: radiusText(p.Radius), MustMatch: true},
		{Name: "load.kind", Value: string(cfg.Load.Kind), MustMatch: true},
		{Name: "load.chunks", Value: strconv.Itoa(cfg.Load.Chunks), MustMatch: true},
		{Name: "load.proximity-offset", Value: strconv.Itoa(cfg.Load.ProximityOffset)},
		{Name: "network.radius-transition", Value: string(p.RadiusTransition)},

		{Name: "nodes.radius", Value: ofNodes(p, func(g network.Group) string { return radiusText(g.Radius) })},
		{Name: "nodes.reachable", Value: ofNodes(p, func(g network.Group) string { return result.YesNo(g.Reachable) })},
		{Name: "nodes.public", Value: ofNodes(p, func(g network.Group) string { return result.YesNo(g.Public) })},
		{Name: "nodes.extra-latency", Value: ofNodes(p, func(g network.Group) string { return g.ExtraLatency.String() })},
		{Name: "nodes.stall-share", Value: ofNodes(p, func(g network.Group) string { return floatText(g.StallShare) })},
		{Name: "nodes.fault", Value: ofNodes(p, func(g network.Group) string { return faultText(g.Fault) })},

		{Name: "origin.full-node", Value: result.YesNo(p.Origin.FullNode)},
		{Name: "origin.overlay-prefix", Value: p.Origin.OverlayPrefix},
		{Name: "origin.missing-peers-share", Value: floatText(p.Origin.MissingPeersShare)},
		{Name: "origin.outage", Value: outageText(p.Origin.OutageFrom, p.Origin.OutageUntil)},
		{Name: "origin.radius-change", Value: string(p.Origin.RadiusChange)},

		{Name: "model.credit", Value: string(p.Credit.Mode)},
		{Name: "model.credit-threshold", Value: floatText(p.Credit.Threshold)},
		{Name: "model.credit-refresh-rate", Value: floatText(p.Credit.RefreshRate)},
		{Name: "model.healthy-share", Value: floatText(p.HealthyShare)},
		{Name: "model.unhealthy-latency", Value: p.UnhealthyLatency.String()},
		{Name: "model.stream-reset-share", Value: floatText(p.StreamResetShare)},
		{Name: "model.dead-neighborhood-share", Value: floatText(p.DeadNeighborhoodShare)},
		{Name: "model.dead-prefix", Value: p.DeadPrefix},

		{Name: "stop.network-time", Value: cfg.Stop.NetworkTime.String()},
		{Name: "stop.same-chunk-same-node", Value: strconv.Itoa(cfg.Stop.SameChunkSameNode)},
	}
}

// ofNodes writes the value of every full node, in the order of the node groups.
func ofNodes(p network.Params, value func(network.Group) string) string {
	var (
		counts []int
		values []string
	)
	for _, g := range p.Groups {
		counts = append(counts, g.Count)
		values = append(values, value(g))
	}
	return result.RunLengths(counts, values)
}

func radiusText(radius uint8) string { return strconv.Itoa(int(radius)) }

func floatText(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// faultText is "none", or the kind of the fault with its end and, for missing
// peers, their share.
func faultText(f *network.Fault) string {
	if f == nil {
		return "none"
	}
	text := string(f.Kind)
	if f.Until > 0 {
		text += " until " + f.Until.String()
	}
	if f.Kind == scenario.FaultMissingPeers {
		text += " share " + floatText(f.MissingShare)
	}
	return text
}

// outageText is empty for an origin without an outage.
func outageText(from, until time.Duration) string {
	if until == 0 {
		return ""
	}
	return from.String() + "-" + until.String()
}
