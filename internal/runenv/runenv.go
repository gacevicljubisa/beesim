// Package runenv has the names of the environment variables with which the
// runner (cmd/beesim) tells the test of a simulator (package simtest) what
// to do.
package runenv

const (
	Scenario = "BEESIM_SCENARIO" // the scenario file
	Results  = "BEESIM_RESULTS"  // the results file
	Run      = "BEESIM_RUN"      // the id of the run
	// Deterministic is not empty when the test must have a select that is not random
	Deterministic = "BEESIM_DETERMINISTIC"
)
