package scenario

import (
	"errors"
	"fmt"
	"regexp"
)

var (
	name   = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	hexStr = regexp.MustCompile(`^[0-9a-f]*$`)
)

func share(v float64) bool { return v >= 0 && v <= 1 }

// validate checks the scenario and sets the default values.
func (s *Scenario) validate() error {
	if !name.MatchString(s.Simulator) {
		return errors.New("simulator: name of a simulator folder is required")
	}
	if s.Bee.Candidate == "" {
		return errors.New("bee.candidate is required")
	}
	for n := range s.Bee.Other {
		if !name.MatchString(n) || n == Candidate {
			return fmt.Errorf("bee.other: %q is not a valid name (lower case letters, digits, underscore; not %q)", n, Candidate)
		}
	}
	if len(s.Network.NodeGroups) == 0 {
		return errors.New("network.node-groups: at least one group is required")
	}
	names := make(map[string]bool)
	for i, g := range s.Network.NodeGroups {
		if g.Name == "" || names[g.Name] {
			return fmt.Errorf("network.node-groups[%d]: every group needs its own name", i)
		}
		names[g.Name] = true
		if g.Count <= 0 {
			return fmt.Errorf("network.node-groups[%d]: count must be positive", i)
		}
		if _, ok := s.Bee.Other[g.Version]; !ok && g.Version != Candidate {
			return fmt.Errorf("network.node-groups[%d]: version %q is not %q and not in bee.other", i, g.Version, Candidate)
		}
		if !share(g.StallShare) {
			return fmt.Errorf("network.node-groups[%d]: stall-share must be between 0 and 1", i)
		}
		if f := g.Fault; f != nil {
			switch f.Kind {
			case "warmup", "no-peers", "missing-peers":
			default:
				return fmt.Errorf("network.node-groups[%d]: fault.kind %q is not warmup, no-peers or missing-peers", i, f.Kind)
			}
			if !share(f.MissingShare) {
				return fmt.Errorf("network.node-groups[%d]: fault.missing-share must be between 0 and 1", i)
			}
			if f.MissingShare == 0 {
				f.MissingShare = 0.5
			}
		}
	}
	switch s.Network.RadiusTransition {
	case "", "early", "late":
	default:
		return fmt.Errorf("network.radius-transition: %q is not early or late", s.Network.RadiusTransition)
	}
	if s.Network.Origin.Version == "" {
		s.Network.Origin.Version = Candidate
	}
	o := s.Network.Origin
	if _, ok := s.Bee.Other[o.Version]; !ok && o.Version != Candidate {
		return fmt.Errorf("network.origin.version: %q is not %q and not in bee.other", o.Version, Candidate)
	}
	switch o.RadiusChange {
	case "", "step", "down", "flap":
	default:
		return fmt.Errorf("network.origin.radius-change: %q is not step, down or flap", o.RadiusChange)
	}
	if !hexStr.MatchString(o.OverlayPrefix) || !hexStr.MatchString(s.Model.DeadPrefix) {
		return errors.New("network.origin.overlay-prefix and model.dead-prefix must be lower case hex")
	}
	if !share(o.MissingPeersShare) || !share(s.Model.StreamResetShare) || !share(s.Model.DeadNeighborhoodShare) {
		return errors.New("a share must be between 0 and 1")
	}
	if o.Outage != nil && o.Outage.Until <= o.Outage.From {
		return errors.New("network.origin.outage: until must be after from")
	}
	if s.Network.Radius > 16 || s.Nodes() < 1<<s.Network.Radius {
		return fmt.Errorf("network: %d nodes are fewer than the %d neighborhoods of radius %d", s.Nodes(), 1<<s.Network.Radius, s.Network.Radius)
	}
	switch s.Load.Kind {
	case "upload", "hot-neighborhood", "near-origin":
	default:
		return fmt.Errorf("load.kind: %q is not upload, hot-neighborhood or near-origin", s.Load.Kind)
	}
	if s.Load.Chunks <= 0 {
		return errors.New("load.chunks must be positive")
	}
	switch s.Model.Credit {
	case "", "off", "discrete", "continuous":
	default:
		return fmt.Errorf("model.credit: %q is not off, discrete or continuous", s.Model.Credit)
	}
	if s.Model.CreditThreshold == 0 {
		s.Model.CreditThreshold = 13_500_000
	}
	if s.Model.CreditRefreshRate == 0 {
		s.Model.CreditRefreshRate = 4_500_000
	}
	if len(s.Seeds) == 0 {
		s.Seeds = []int64{1}
	}
	if s.Model.HealthyShare == 0 {
		s.Model.HealthyShare = 0.32
	}
	return nil
}
