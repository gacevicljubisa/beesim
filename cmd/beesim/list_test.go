package main

import (
	"slices"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/scenario"
)

func TestBeeVersionsSorted(t *testing.T) {
	t.Parallel()

	got := beeVersions(scenario.Bee{
		Candidate: "master",
		Other:     map[string]string{"v285": "v2.8.5", "v283": "v2.8.3", "v284": "v2.8.4", "v282": "v2.8.2", "fork": "../bee"},
	})
	want := []string{"candidate=master", "fork=../bee", "v282=v2.8.2", "v283=v2.8.3", "v284=v2.8.4", "v285=v2.8.5"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
