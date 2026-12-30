// Package simtest is what the tests of the simulators share: the body of a
// TestScenario test (run.go) and the reading of the metrics that the Bee code
// of a node exports (metrics.go).
//
// A simulator is a Go test because of testing/synctest: inside the bubble
// time is virtual, so minutes of network time take seconds.
package simtest

import (
	"fmt"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/runenv"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// Simulation is one run of a simulator for one seed.
type Simulation interface {
	Run()                  // called inside the synctest bubble
	Result() result.Result // what the run measured
}

// Run is the body of a TestScenario test. It skips the test when the
// runner did not start it. For every seed it builds a simulation, runs
// it in a bubble, fills Format, Scenario, Simulator, Seed, Run, Deterministic,
// Time and WallSeconds of the result, adds it to the results file, and logs
// every failure value above 0.
func Run(t *testing.T, build func(sc *scenario.Scenario, seed int64) (Simulation, error)) {
	t.Helper()
	path := os.Getenv(runenv.Scenario)
	if path == "" {
		t.Skip("start a scenario with: go run ./cmd/beesim run <scenario file>")
	}
	sc, err := scenario.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	deterministic := os.Getenv(runenv.Deterministic) != ""
	if deterministic && !selectIsOrdered() {
		t.Fatal("the run must be deterministic, but the select of this Go is random")
	}
	name := scenario.Name(path)
	for _, seed := range sc.Seeds {
		t.Run(fmt.Sprintf("%s/seed=%d", name, seed), func(t *testing.T) {
			// Building takes real time, so it is done outside of the bubble.
			sim, err := build(sc, seed)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			synctest.Test(t, func(*testing.T) { sim.Run() })

			res := sim.Result()
			res.Format = result.Format
			res.Scenario, res.Simulator, res.Seed = name, sc.Simulator, seed
			res.Run = os.Getenv(runenv.Run)
			res.Deterministic = deterministic
			res.Time = time.Now().UTC().Format(time.RFC3339)
			res.WallSeconds = time.Since(start).Seconds()
			report(t, res)
		})
	}
}

// selectIsOrdered reports whether a select with two ready cases always takes
// the same one. With the random select of Go the chance for that is 2^-63.
func selectIsOrdered() bool {
	a, b := make(chan int), make(chan int)
	close(a)
	close(b)
	var tookA int
	const tries = 64
	for range tries {
		select {
		case <-a:
			tookA++
		case <-b:
		}
	}
	return tookA == 0 || tookA == tries
}

// report adds the result to the results file, when the runner named one, and
// logs what went wrong in the run.
func report(t *testing.T, res result.Result) {
	t.Helper()
	if file := os.Getenv(runenv.Results); file != "" {
		if err := result.Append(file, res); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range res.Measured {
		if v.Failure && v.Value > 0 {
			t.Logf("%s = %v", v.Name, v.Value)
		}
	}
}
