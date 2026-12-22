package pushsync_test

import (
	"testing"

	"github.com/gacevicljubisa/beesim/internal/scenario"
	"github.com/gacevicljubisa/beesim/internal/simtest"
	"github.com/gacevicljubisa/beesim/simulators/pushsync"
)

// TestScenario runs one scenario file, once for each of its seeds, and adds
// one line for each run to the results file. The runner starts it:
//
//	go run ./cmd/beesim run scenarios/pushsync-small.yaml
//
// The runner prepares the Bee versions of the scenario and sets the
// variables of package runenv. Package simtest does the rest, and says why a
// simulator is a test.
func TestScenario(t *testing.T) {
	simtest.Run(t, func(sc *scenario.Scenario, seed int64) (simtest.Simulation, error) {
		sec, err := pushsync.LoadSection(sc)
		if err != nil {
			return nil, err
		}
		return pushsync.New(pushsync.ConfigFromScenario(sc, sec, seed))
	})
}
