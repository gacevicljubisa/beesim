package pushsync

import (
	"errors"
	"fmt"
	"time"

	"github.com/gacevicljubisa/beesim/internal/network"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// simulatorName is the value of "simulator" in the scenario files of pushsync.
const simulatorName = "pushsync"

// Section is the part of a scenario file that belongs to pushsync.
type Section struct {
	Origin Origin `yaml:"origin"`
	Load   Load   `yaml:"load"`
	Stop   Stop   `yaml:"stop"`
}

// Origin is the node that uploads.
type Origin struct {
	// Version is "candidate" or a name of bee.other. Default "candidate".
	Version  string `yaml:"version"`
	FullNode bool   `yaml:"full-node"`
	// OverlayPrefix is the hex prefix of the overlay address of the origin.
	OverlayPrefix string `yaml:"overlay-prefix"`
	// MissingPeersShare: the origin does not have this share of its peers in
	// the bins below the radius (a node with few connections).
	MissingPeersShare float64 `yaml:"missing-peers-share"`
	// Outage is a time in which no stream of the origin opens.
	Outage *Outage `yaml:"outage"`
	// RadiusChange changes the radius of the origin during the upload:
	// "step" (radius-1 for 12 s, then the radius), "down" (the opposite) or
	// "flap" (a change every 4 s).
	RadiusChange network.RadiusChange `yaml:"radius-change"`
}

// Outage is a part of the upload, in network time.
type Outage struct {
	From  time.Duration `yaml:"from"`
	Until time.Duration `yaml:"until"`
}

// Stop ends a run that does not end by itself.
type Stop struct {
	// NetworkTime: no new stream opens after this time.
	NetworkTime time.Duration `yaml:"network-time"`
	// SameChunkSameNode: the run stops when one node got one chunk this many
	// times from other nodes.
	SameChunkSameNode int `yaml:"same-chunk-same-node"`
}

// LoadSection reads the section, sets its default values and checks it. A
// scenario of another simulator is an error.
func LoadSection(sc *scenario.Scenario) (Section, error) {
	if sc.Simulator != simulatorName {
		return Section{}, fmt.Errorf("the scenario is for the simulator %q, not for %q", sc.Simulator, simulatorName)
	}
	var sec Section
	if err := sc.DecodeSection(&sec); err != nil {
		return Section{}, err
	}
	if sec.Origin.Version == "" {
		sec.Origin.Version = scenario.Candidate
	}
	if err := sec.validate(sc); err != nil {
		return Section{}, err
	}
	return sec, nil
}

// validate returns the first problem of the section. sc has the Bee versions.
func (s Section) validate(sc *scenario.Scenario) error {
	o := s.Origin
	if !sc.HasVersion(o.Version) {
		return fmt.Errorf("pushsync.origin.version: %q is not %q and not in bee.other", o.Version, scenario.Candidate)
	}
	if !o.RadiusChange.Valid() {
		return fmt.Errorf("pushsync.origin.radius-change: %q is not step, down or flap", o.RadiusChange)
	}
	if o.RadiusChange != "" && sc.Network.Radius == 0 {
		return errors.New("pushsync.origin.radius-change needs network.radius above 0")
	}
	if !scenario.IsHex(o.OverlayPrefix) {
		return errors.New("pushsync.origin.overlay-prefix must be lower case hex")
	}
	if !scenario.IsShare(o.MissingPeersShare) {
		return errors.New("pushsync.origin.missing-peers-share must be between 0 and 1")
	}
	if o.Outage != nil && (o.Outage.From < 0 || o.Outage.Until <= o.Outage.From) {
		return errors.New("pushsync.origin.outage: from must not be negative and until must be after from")
	}
	if s.Stop.NetworkTime < 0 || s.Stop.SameChunkSameNode < 0 {
		return errors.New("pushsync.stop: network-time and same-chunk-same-node must not be negative")
	}
	if !s.Load.Kind.Valid() {
		return fmt.Errorf("pushsync.load.kind: %q is not upload, hot-neighborhood or near-origin", s.Load.Kind)
	}
	if s.Load.Chunks <= 0 {
		return errors.New("pushsync.load.chunks must be positive")
	}
	if s.Load.Kind == LoadNearOrigin {
		radius, offset := sc.Network.Radius, s.Load.ProximityOffset
		if lowest, highest := s.Load.proximityOffsets(radius); offset < lowest || offset > highest {
			return fmt.Errorf("pushsync.load.proximity-offset: %d is not between %d and %d, the range for %d chunks at radius %d",
				offset, lowest, highest, s.Load.Chunks, radius)
		}
	}
	return nil
}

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
