package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

const selfModule = "github.com/gacevicljubisa/beesim"

// repoRoot returns the root folder of the beesim repository that holds
// the working folder. It does not change the working folder.
func repoRoot() (string, error) {
	const hint = "run this command in the beesim repository"

	out, err := exec.Command("go", "list", "-m", "-f", "{{.Path}} {{.Dir}}").Output()
	if err != nil {
		// the text that the Go tool wrote says more than its exit code
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return "", fmt.Errorf("%s: go list: %s", hint, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", fmt.Errorf("%s: go list: %w", hint, err)
	}
	module, root, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	if module != selfModule {
		return "", fmt.Errorf("%s: the module of this folder is %s", hint, module)
	}
	return root, nil
}

// defaultResults is the results file of a scenario when run has no -o,
// relative to the root folder of the repository.
func defaultResults(scenarioName string) string {
	return filepath.Join("results", scenarioName+".jsonl")
}
