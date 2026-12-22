package network

import (
	"time"

	"github.com/ethersphere/bee/v2/pkg/stabilization"
	stabilizationmock "github.com/ethersphere/bee/v2/pkg/stabilization/mock"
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
// a run with Params.RadiusTransition. born is the start time of the node.
func (g *Graph) RadiusFunc(i int, born time.Time) func() (uint8, error) {
	var (
		p   = g.P
		rad = g.Radius[i]
	)
	radius := func() (uint8, error) { return rad, nil }
	if mode := p.Origin.RadiusChange; i == g.Origin && mode != "" {
		radius = func() (uint8, error) {
			age := time.Since(born)
			if mode == RadiusStep && age < radiusStep || mode == RadiusDown && age >= radiusStep || mode == RadiusFlap && (age/radiusFlap)%2 == 0 {
				return p.Radius - 1, nil
			}
			return p.Radius, nil
		}
	}
	if p.RadiusTransition != "" && (i == g.Origin || rad == p.Radius) {
		at := transitionStart + time.Duration(unit(uint64(p.Seed), drawTransition, uint64(i))*float64(transitionEnd-transitionStart))
		if i == g.Origin {
			at = transitionStart
			if p.RadiusTransition == TransitionLate {
				at = transitionEnd
			}
		}
		radius = func() (uint8, error) {
			if time.Since(born) < at {
				return p.Radius - 1, nil
			}
			return p.Radius, nil
		}
	}
	return radius
}

// Stabilization returns what node i reports about its warmup. A node is
// stabilized from its start; a node of a group with the fault "warmup" is
// stabilized at the end of the fault.
func (g *Graph) Stabilization(i int, born time.Time) stabilization.Subscriber {
	if f := g.fault(i); f != nil && f.Kind == FaultWarmup {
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
