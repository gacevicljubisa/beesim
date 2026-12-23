package network

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// radiusAt returns the radius of node i at the age. It must run inside a
// synctest bubble, where the clock does not move while code runs.
func radiusAt(t *testing.T, g *Graph, i int, age time.Duration) uint8 {
	t.Helper()
	rad, err := g.RadiusFunc(i, time.Now().Add(-age))()
	if err != nil {
		t.Fatal(err)
	}
	return rad
}

// radiusGraph is the pinned network with the two settings that change a radius.
func radiusGraph(originChange RadiusChange, transition scenario.RadiusTransition) *Graph {
	p := pinParams()
	p.Origin.RadiusChange, p.RadiusTransition = originChange, transition
	return NewGraph(p)
}

func TestRadiusFunc(t *testing.T) {
	rad := pinParams().Radius
	low := rad - 1

	for _, tc := range []struct {
		name       string
		change     RadiusChange
		transition scenario.RadiusTransition
		// the origin has radius want[i] from ages[i] to the next age
		ages []time.Duration
		want []uint8
	}{
		{"step", RadiusStep, "", []time.Duration{0, 12 * time.Second}, []uint8{low, rad}},
		{"down", RadiusDown, "", []time.Duration{0, 12 * time.Second}, []uint8{rad, low}},
		{"flap", RadiusFlap, "", []time.Duration{0, 4 * time.Second, 8 * time.Second, 12 * time.Second}, []uint8{low, rad, low, rad}},
		{"early transition", "", scenario.TransitionEarly, []time.Duration{0, 8 * time.Second}, []uint8{low, rad}},
		{"late transition", "", scenario.TransitionLate, []time.Duration{0, 28 * time.Second}, []uint8{low, rad}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := radiusGraph(tc.change, tc.transition)
			wantRadius := func(t *testing.T, age time.Duration, want uint8) {
				t.Helper()
				if got := radiusAt(t, g, g.Origin, age); got != want {
					t.Errorf("at %s: radius %d, want %d", age, got, want)
				}
			}
			synctest.Test(t, func(t *testing.T) {
				for i, age := range tc.ages {
					if i > 0 {
						wantRadius(t, age-time.Nanosecond, tc.want[i-1])
					}
					wantRadius(t, age, tc.want[i])
				}
			})
		})
	}
}

func TestRadiusTransitionOfFullNodes(t *testing.T) {
	rad := pinParams().Radius
	low := rad - 1
	g := radiusGraph("", scenario.TransitionEarly)
	synctest.Test(t, func(t *testing.T) {
		for i := range g.Origin {
			// one radius per second of the run
			var seen []uint8
			for age := time.Duration(0); age <= 30*time.Second; age += time.Second {
				seen = append(seen, radiusAt(t, g, i, age))
			}
			changes := slices.Compact(slices.Clone(seen))
			if own := g.Nodes[i].Radius; own != rad {
				if !slices.Equal(changes, []uint8{own}) {
					t.Errorf("node %d: radius goes %v, want %d all the time", i, changes, own)
				}
				continue
			}
			if !slices.Equal(changes, []uint8{low, rad}) {
				t.Errorf("node %d: radius goes %v, want one change from %d to %d", i, changes, low, rad)
			}
			if seen[8] != low || seen[28] != rad {
				t.Errorf("node %d does not change between 8s and 28s: %v", i, seen)
			}
		}
	})
}

func TestStabilization(t *testing.T) {
	p := pinParams()
	p.Groups[1].Fault = &Fault{Kind: scenario.FaultWarmup, Until: 5 * time.Second}
	g := NewGraph(p)
	warming, other := firstOfGroup(g, 1), firstOfGroup(g, 0)

	synctest.Test(t, func(t *testing.T) {
		born := time.Now()
		slow, ready := g.Stabilization(warming, born), g.Stabilization(other, born)
		if !ready.IsStabilized() || !g.Stabilization(g.Origin, born).IsStabilized() {
			t.Error("a node without the fault is not stabilized from the start")
		}

		time.Sleep(5*time.Second - time.Nanosecond)
		if slow.IsStabilized() {
			t.Error("stabilized before the end of the warmup")
		}
		time.Sleep(time.Nanosecond)
		if !slow.IsStabilized() {
			t.Error("not stabilized after the warmup")
		}
	})
}
