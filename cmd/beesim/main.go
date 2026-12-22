// Command beesim runs scenario files and compares their results.
//
//	go run ./cmd/beesim list
//	go run ./cmd/beesim run [-candidate <bee ref or folder>] [-o <results file>] <scenario file>
//	go run ./cmd/beesim compare <baseline> <new>
//	go run ./cmd/beesim clean
//
// Run it in the beesim repository. See README.md.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/gacevicljubisa/beesim/internal/beecode"
)

const usage = `usage:
  beesim list                              the scenarios of the scenarios folder
  beesim run [flags] <scenario file>       run a scenario; flags:
      -candidate <ref or folder>           the Bee code of "candidate" in place of bee.candidate of the file:
                                           a tag, a commit, a branch, or the folder of a local checkout
      -o <results file>                    default results/<scenario name>.jsonl
  beesim compare <baseline> <new>          compare the last runs of two results files (or of two scenario files)
  beesim clean                             remove .build/, the files that a run generated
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
