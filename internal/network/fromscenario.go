package network

import "github.com/gacevicljubisa/beesim/internal/scenario"

// ParamsFromScenario turns the shared part of a scenario and one seed
// into the parameters of the network. The origin is left empty.
func ParamsFromScenario(sc *scenario.Scenario, seed int64) Params {
	m := sc.Model
	p := Params{
		Seed:                  seed,
		Radius:                sc.Network.Radius,
		HealthyShare:          m.HealthyShare,
		UnhealthyLatency:      m.UnhealthyLatency,
		RadiusTransition:      sc.Network.RadiusTransition,
		StreamResetShare:      m.StreamResetShare,
		DeadNeighborhoodShare: m.DeadNeighborhoodShare,
		DeadPrefix:            m.DeadPrefix,
		Credit:                CreditParams{Mode: m.Credit, Threshold: m.CreditThreshold, RefreshRate: m.CreditRefreshRate},
	}
	for _, g := range sc.Network.NodeGroups {
		p.Groups = append(p.Groups, groupFromScenario(g, p.Radius))
	}
	return p
}

// groupFromScenario returns the node group. radius is the radius of the network.
func groupFromScenario(g scenario.NodeGroup, radius uint8) Group {
	grp := Group{
		Name: g.Name, Count: g.Count, Version: g.Version,
		Radius: radius, Reachable: true,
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
		grp.Fault = &Fault{Kind: f.Kind, Until: f.Until, MissingShare: f.MissingShare}
	}
	return grp
}
