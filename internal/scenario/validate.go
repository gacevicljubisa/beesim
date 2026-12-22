package scenario

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

var (
	name     = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	lowerHex = regexp.MustCompile(`^[0-9a-f]*$`)
)

// IsShare reports whether v is a share: a number from 0 to 1.
func IsShare(v float64) bool { return v >= 0 && v <= 1 }

// IsHex reports whether s has only lower case hex digits. An empty text is
// valid: a prefix that is not set.
func IsHex(s string) bool { return lowerHex.MatchString(s) }

// validate checks the shared part and returns the first problem. The default
// values are set before.
func (s *Scenario) validate() error {
	if !name.MatchString(s.Simulator) {
		return errors.New("simulator: name of a simulator folder is required")
	}
	for _, key := range slices.Sorted(maps.Keys(s.Sections)) {
		if key != s.Simulator {
			return fmt.Errorf("unknown key %q: it is not a shared key and not the section %q of the simulator", key, s.Simulator)
		}
	}
	for _, check := range []func() error{s.validateBee, s.validateNetwork, s.validateModel} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Scenario) validateBee() error {
	if s.Bee.Candidate == "" {
		return errors.New("bee.candidate is required")
	}
	for n := range s.Bee.Other {
		if !name.MatchString(n) || n == Candidate {
			return fmt.Errorf("bee.other: %q is not a valid name (lower case letters, digits, underscore; not %q)", n, Candidate)
		}
	}
	return nil
}

func (s *Scenario) validateNetwork() error {
	n := s.Network
	if len(n.NodeGroups) == 0 {
		return errors.New("network.node-groups: at least one group is required")
	}
	names := make(map[string]bool)
	for i, g := range n.NodeGroups {
		if g.Name == "" || names[g.Name] {
			return fmt.Errorf("network.node-groups[%d]: every group needs its own name", i)
		}
		names[g.Name] = true
		if err := s.validateGroup(g); err != nil {
			return fmt.Errorf("network.node-groups[%d]: %w", i, err)
		}
	}
	if !n.RadiusTransition.Valid() {
		return fmt.Errorf("network.radius-transition: %q is not early or late", n.RadiusTransition)
	}
	if n.Radius > 16 || s.Nodes() < 1<<n.Radius {
		return fmt.Errorf("network: %d nodes are fewer than the %d neighborhoods of radius %d", s.Nodes(), 1<<n.Radius, n.Radius)
	}
	return nil
}

func (s *Scenario) validateGroup(g NodeGroup) error {
	if g.Count <= 0 {
		return errors.New("count must be positive")
	}
	if !s.HasVersion(g.Version) {
		return fmt.Errorf("version %q is not %q and not in bee.other", g.Version, Candidate)
	}
	if !IsShare(g.StallShare) {
		return errors.New("stall-share must be between 0 and 1")
	}
	if g.Fault == nil {
		return nil
	}
	if !g.Fault.Kind.Valid() {
		return fmt.Errorf("fault.kind %q is not warmup, no-peers or missing-peers", g.Fault.Kind)
	}
	if !IsShare(g.Fault.MissingShare) {
		return errors.New("fault.missing-share must be between 0 and 1")
	}
	return nil
}

func (s *Scenario) validateModel() error {
	m := s.Model
	if !m.Credit.Valid() {
		return fmt.Errorf("model.credit: %q is not off, discrete or continuous", m.Credit)
	}
	if !IsShare(m.StreamResetShare) {
		return errors.New("model.stream-reset-share must be between 0 and 1")
	}
	if !IsShare(m.DeadNeighborhoodShare) {
		return errors.New("model.dead-neighborhood-share must be between 0 and 1")
	}
	if !IsHex(m.DeadPrefix) {
		return errors.New("model.dead-prefix must be lower case hex")
	}
	return nil
}
