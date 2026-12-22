package network

import "testing"

func TestMixAndUnit(t *testing.T) {
	if got, want := mix(1, 2, 3), uint64(12137764019763327488); got != want {
		t.Errorf("mix(1, 2, 3) = %d, want %d", got, want)
	}
	if got, want := mix(), uint64(11400714819323198485); got != want {
		t.Errorf("mix() = %d, want %d", got, want)
	}
	if got, want := unit(1, 2, 3), 0.6579895059671894; got != want {
		t.Errorf("unit(1, 2, 3) = %v, want %v", got, want)
	}
}
