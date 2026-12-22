package pushsync

import (
	"github.com/gacevicljubisa/beesim/internal/network"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// Config is one run: a network, a load and a stop rule.
type Config struct {
	Network network.Params
	Load    Load
	Stop    Stop
}

// ConfigFromScenario turns a scenario file, its pushsync section and one of
// its seeds into the parameters of a run.
func ConfigFromScenario(sc *scenario.Scenario, sec Section, seed int64) Config {
	p := network.ParamsFromScenario(sc, seed)
	p.Origin = originParams(sec.Origin)
	return Config{Network: p, Load: sec.Load, Stop: sec.Stop}
}

func originParams(o Origin) network.Origin {
	p := network.Origin{
		Version:           o.Version,
		FullNode:          o.FullNode,
		OverlayPrefix:     o.OverlayPrefix,
		MissingPeersShare: o.MissingPeersShare,
		RadiusChange:      o.RadiusChange,
	}
	if o.Outage != nil {
		p.OutageFrom, p.OutageUntil = o.Outage.From, o.Outage.Until
	}
	return p
}
