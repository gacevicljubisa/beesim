package network

import (
	"reflect"
	"testing"
	"time"

	"github.com/gacevicljubisa/beesim/internal/scenario"
)

func TestParamsFromScenario(t *testing.T) {
	yes, no, five := true, false, uint8(5)
	sc := &scenario.Scenario{
		Network: scenario.Network{
			Radius:           6,
			RadiusTransition: scenario.TransitionLate,
			NodeGroups: []scenario.NodeGroup{
				{Name: "plain", Count: 3, Version: "candidate"},
				{Name: "unreachable", Count: 2, Version: "old", Reachable: &no, Radius: &five},
				{Name: "not-public", Count: 1, Version: "old", Public: &no, ExtraLatency: time.Second, StallShare: 0.5},
				{
					Name: "faulty", Count: 1, Version: "old", Reachable: &no, Public: &yes,
					Fault: &scenario.Fault{Kind: scenario.FaultMissingPeers, Until: time.Minute, MissingShare: 0.25},
				},
			},
		},
		Model: scenario.Model{
			Credit: scenario.CreditDiscrete, CreditThreshold: 100, CreditRefreshRate: 10,
			HealthyShare: 0.4, UnhealthyLatency: 2 * time.Second, StreamResetShare: 0.1,
			DeadNeighborhoodShare: 0.2, DeadPrefix: "ab",
		},
	}
	want := Params{
		Seed: 9, Radius: 6,
		Groups: []Group{
			{Name: "plain", Count: 3, Version: "candidate", Radius: 6, Reachable: true, Public: true},
			{Name: "unreachable", Count: 2, Version: "old", Radius: 5},
			{Name: "not-public", Count: 1, Version: "old", Radius: 6, Reachable: true, ExtraLatency: time.Second, StallShare: 0.5},
			{
				Name: "faulty", Count: 1, Version: "old", Radius: 6, Public: true,
				Fault: &Fault{Kind: scenario.FaultMissingPeers, Until: time.Minute, MissingShare: 0.25},
			},
		},
		HealthyShare: 0.4, UnhealthyLatency: 2 * time.Second, RadiusTransition: scenario.TransitionLate,
		StreamResetShare: 0.1, DeadNeighborhoodShare: 0.2, DeadPrefix: "ab",
		Credit: CreditParams{Mode: scenario.CreditDiscrete, Threshold: 100, RefreshRate: 10},
	}
	if got := ParamsFromScenario(sc, 9); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestRadiusChangeValid(t *testing.T) {
	for change, want := range map[RadiusChange]bool{"": true, RadiusStep: true, RadiusDown: true, RadiusFlap: true, "x": false} {
		if got := change.Valid(); got != want {
			t.Errorf("RadiusChange(%q).Valid() = %v, want %v", change, got, want)
		}
	}
}
