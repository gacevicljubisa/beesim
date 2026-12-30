// Command beesim runs scenario files and compares their results.
//
//	go run ./cmd/beesim list
//	go run ./cmd/beesim run [-candidate <bee ref or folder>] [-o <results file>] [-deterministic] <scenario file>
//	go run ./cmd/beesim compare [-exact] <baseline> <new>
//	go run ./cmd/beesim clean
//
// Run it in the beesim repository. See README.md.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gacevicljubisa/beesim/internal/beecode"
)

const selfModule = "github.com/gacevicljubisa/beesim"

const usage = `usage:
  beesim list                              the scenarios of the scenarios folder
  beesim run [flags] <scenario file>       run a scenario; flags:
      -candidate <ref or folder>           the Bee code of "candidate" in place of bee.candidate of the file:
                                           a tag, a commit, a branch, or the folder of a local checkout
      -o <results file>                    default results/<scenario name>.jsonl
      -deterministic                       the same code and seed give the same numbers; uses a changed copy of Go
  beesim compare [flags] <baseline> <new>  compare the last runs of two results files (or of two scenario files); flags:
      -exact                               compare every value of two deterministic runs, without rounding;
                                           the exit status is 0 only when they are all equal
  beesim clean                             remove .build/, the files that a run generated and the copy of Go
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "list":
		err = list()
	case "run":
		err = run(args)
	case "compare":
		err = compare(args)
	case "clean":
		err = clean()
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "beesim:", err)
		os.Exit(exitStatus(err))
	}
}

// exitStatus is the exit status of beesim for an error. After an interrupt it
// is the one that a shell gives to a command that Ctrl-C ended.
func exitStatus(err error) int {
	if errors.Is(err, errInterrupted) {
		return 130
	}
	return 1
}

// clean removes the files that a run generated.
func clean() error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return beecode.Clean(root)
}

// repoRoot returns the root folder of the beesim repository that holds
// the working folder. It does not change the working folder.
func repoRoot() (string, error) {
	const hint = "run this command in the beesim repository"

	cmd := exec.Command("go", "list", "-m", "-f", "{{.Path}} {{.Dir}}")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.Output()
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
