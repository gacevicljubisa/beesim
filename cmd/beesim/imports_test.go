package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The commands and the packages that they use must build without Bee: the Bee
// version of a run is chosen while the command runs. They must not know a
// simulator either.
func TestNoBeeInTheCommands(t *testing.T) {
	t.Parallel()

	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps",
		"./cmd/beesim", "./internal/scenario", "./internal/result", "./internal/beecode", "./internal/runenv")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, pkg := range strings.Fields(string(out)) {
		for _, prefix := range []string{"github.com/ethersphere/bee/v2", "github.com/gacevicljubisa/beesim/simulators/"} {
			if strings.HasPrefix(pkg, prefix) {
				t.Errorf("the commands import %s", pkg)
			}
		}
	}
}
