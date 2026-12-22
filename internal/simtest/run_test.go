package simtest_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/runenv"
	"github.com/gacevicljubisa/beesim/internal/scenario"
	"github.com/gacevicljubisa/beesim/internal/simtest"
)

// sleeper is a simulation that only waits.
type sleeper struct{}

func (sleeper) Run() { time.Sleep(time.Hour) }

func (sleeper) Result() result.Result {
	return result.Result{Unit: result.Unit{Name: "nap", Count: 1}}
}

const twoSeeds = `
simulator: fake
bee: {candidate: v2.8.5}
network:
  node-groups:
    - {name: new, count: 1, version: candidate}
fake: {size: 1}
seeds: [3, 4]
`

// The tests of Run set environment variables, so they cannot be parallel.

func TestRunSkipsWithoutRunner(t *testing.T) {
	t.Setenv(runenv.Scenario, "")

	var inner *testing.T
	built := false
	t.Run("without runner", func(t *testing.T) {
		inner = t
		simtest.Run(t, func(*scenario.Scenario, int64) (simtest.Simulation, error) {
			built = true
			return sleeper{}, nil
		})
	})
	if !inner.Skipped() {
		t.Error("the test was not skipped")
	}
	if built {
		t.Error("build was called")
	}
}

func TestRunWritesOneLinePerSeed(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "two-seeds.yaml")
	if err := os.WriteFile(file, []byte(twoSeeds), 0o644); err != nil {
		t.Fatal(err)
	}
	results := filepath.Join(dir, "results.jsonl")
	t.Setenv(runenv.Scenario, file)
	t.Setenv(runenv.Results, results)
	t.Setenv(runenv.Run, "run-1")

	start := time.Now()
	simtest.Run(t, func(*scenario.Scenario, int64) (simtest.Simulation, error) {
		return sleeper{}, nil
	})
	if d := time.Since(start); d > time.Minute {
		t.Errorf("the run took %s: the hour must be virtual time", d)
	}

	rows, err := result.Load(results)
	if err != nil {
		t.Fatal(err)
	}
	var seeds []int64
	for _, r := range rows {
		seeds = append(seeds, r.Seed)
		if r.Run != "run-1" || r.Scenario != "two-seeds" || r.Simulator != "fake" {
			t.Errorf("run, scenario, simulator: got %q, %q, %q", r.Run, r.Scenario, r.Simulator)
		}
		if _, err := time.Parse(time.RFC3339, r.Time); err != nil {
			t.Errorf("time: %v", err)
		}
		if r.Format != result.Format {
			t.Errorf("format: got %d, want %d", r.Format, result.Format)
		}
		if want := (result.Unit{Name: "nap", Count: 1}); r.Unit != want {
			t.Errorf("unit: got %+v, want the value of the simulation", r.Unit)
		}
	}
	if want := []int64{3, 4}; !slices.Equal(seeds, want) {
		t.Errorf("seeds: got %v, want %v", seeds, want)
	}
}
