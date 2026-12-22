package pushsync_test

import (
	"fmt"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gacevicljubisa/beesim/pushsync"
	"github.com/gacevicljubisa/beesim/result"
	"github.com/gacevicljubisa/beesim/scenario"
)

// TestScenario runs one scenario file, once for each of its seeds, and adds
// one line for each run to the results file. The runner starts it:
//
//	go run ./cmd/beesim run scenarios/pushsync-small.yaml
//
// The runner prepares the Bee versions of the scenario and sets the
// variables BEESIM_SCENARIO (the scenario file), BEESIM_RESULTS (the results
// file) and BEESIM_RUN (the id of the run).
//
// It is a test because of testing/synctest: inside the bubble time is
// virtual, so minutes of network time take seconds.
func TestScenario(t *testing.T) {
	path := os.Getenv("BEESIM_SCENARIO")
	if path == "" {
		t.Skip("start a scenario with: go run ./cmd/beesim run <scenario file>")
	}
	sc, err := scenario.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	name := scenario.Name(path)
	for _, seed := range sc.Seeds {
		t.Run(fmt.Sprintf("%s/seed=%d", name, seed), func(t *testing.T) {
			sim, err := pushsync.New(pushsync.ConfigFromScenario(sc, seed))
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			synctest.Test(t, func(*testing.T) { sim.Run() })

			res := sim.Result()
			res.Scenario, res.Simulator, res.Seed = name, sc.Simulator, seed
			res.Run = os.Getenv("BEESIM_RUN")
			res.Time = time.Now().UTC().Format(time.RFC3339)
			res.WallSeconds = time.Since(start).Seconds()
			if file := os.Getenv("BEESIM_RESULTS"); file != "" {
				if err := result.Append(file, res); err != nil {
					t.Fatal(err)
				}
			}
			for _, v := range res.Measured {
				if v.Failure && v.Value > 0 {
					t.Logf("%s = %v", v.Name, v.Value)
				}
			}
		})
	}
}
