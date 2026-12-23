package network

import (
	"time"

	"github.com/ethersphere/bee/v2/pkg/stabilization"
	stabilizationmock "github.com/ethersphere/bee/v2/pkg/stabilization/mock"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// Times of the radius changes, in network time.
const (
	radiusStep      = 12 * time.Second
	radiusFlap      = 4 * time.Second
	transitionStart = 8 * time.Second
	transitionEnd   = 28 * time.Second
)

// RadiusFunc returns the function that gives the storage radius of node i.
// The radius is fixed, except for the origin with Origin.RadiusChange and for
// a run with Params.RadiusTransition. When both are set, the origin follows
// only the transition. born is the start time of the node.
func (g *Graph) RadiusFunc(i int, born time.Time) func() (uint8, error) {
	var (
		p   = g.Params
		own = g.Nodes[i].Radius
	)
	// lowered returns the radius of the network, or one less while low is true
	lowered := func(low func(age time.Duration) bool) func() (uint8, error) {
		return func() (uint8, error) {
			if low(time.Since(born)) && p.Radius > 0 {
				return p.Radius - 1, nil
			}
			return p.Radius, nil
		}
	}
	switch {
	case p.RadiusTransition != "" && (g.IsOrigin(i) || own == p.Radius):
		at := g.transitionTime(i)
		return lowered(func(age time.Duration) bool { return age < at })
	case p.Origin.RadiusChange != "" && g.IsOrigin(i):
		return lowered(p.Origin.RadiusChange.low)
	default:
		return func() (uint8, error) { return own, nil }
	}
}

// low reports whether the radius of the origin is radius-1 at the age.
func (c RadiusChange) low(age time.Duration) bool {
	switch c {
	case RadiusStep:
		return age < radiusStep
	case RadiusDown:
		return age >= radiusStep
	case RadiusFlap:
		return (age/radiusFlap)%2 == 0
	default:
		return false
	}
}

// transitionTime returns the age at which node i moves to the new radius.
func (g *Graph) transitionTime(i int) time.Duration {
	if !g.IsOrigin(i) {
		share := unit(uint64(g.Params.Seed), drawTransition, uint64(i))
		return transitionStart + time.Duration(share*float64(transitionEnd-transitionStart))
	}
	if g.Params.RadiusTransition == scenario.TransitionLate {
		return transitionEnd
	}
	return transitionStart
}

// Stabilization returns what node i reports about its warmup. A node is
// stabilized from its start; a node of a group with the fault "warmup" is
// stabilized at the end of the fault.
func (g *Graph) Stabilization(i int, born time.Time) stabilization.Subscriber {
	if f := g.fault(i); f != nil && f.Kind == scenario.FaultWarmup {
		return warmup{stabilizationmock.NewSubscriber(false), f.end(born)}
	}
	return stabilizationmock.NewSubscriber(true)
}

// warmup is not stabilized until end.
type warmup struct {
	stabilization.Subscriber
	end time.Time
}

func (w warmup) IsStabilized() bool { return !time.Now().Before(w.end) }
