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
	"path/filepath"
	"strings"

	"github.com/gacevicljubisa/beesim/result"
	"github.com/gacevicljubisa/beesim/scenario"
)

const usage = `usage:
  beesim list                              the scenarios of the scenarios folder
  beesim run [flags] <scenario file>       run a scenario; flags:
      -candidate <ref or folder>           the Bee code of "candidate" in place of bee.candidate of the file:
                                           a tag, a commit, a branch, or the folder of a local checkout
      -o <results file>                    default results/<scenario name>.jsonl
  beesim compare <baseline> <new>          compare the last runs of two results files (or of two scenario files)
  beesim clean                             remove the files that a run wrote into the source folders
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
		err = inRepository(clean)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "beesim:", err)
		os.Exit(1)
	}
}

// list prints the scenarios of the scenarios folder.
func list() error {
	return inRepository(func() error {
		files, _ := filepath.Glob("scenarios/*.yaml")
		private, _ := filepath.Glob("scenarios/private/*.yaml")
		for _, f := range append(files, private...) {
			sc, err := scenario.LoadFile(f)
			if err != nil {
				fmt.Printf("%s\n    not valid: %v\n", f, err)
				continue
			}
			versions := []string{scenario.Candidate + "=" + sc.Bee.Candidate}
			for name, ref := range sc.Bee.Other {
				versions = append(versions, name+"="+ref)
			}
			fmt.Printf("%s\n    %s\n    simulator %s, %d nodes, radius %d, seeds %v; bee: %s\n",
				f, sc.About, sc.Simulator, sc.Nodes(), sc.Network.Radius, sc.Seeds, strings.Join(versions, ", "))
		}
		return nil
	})
}

// compare prints the differences between the last runs of two results files.
func compare(args []string) error {
	if len(args) != 2 {
		return errors.New("compare needs two results files: the baseline and the new run")
	}
	var runs [2][]result.Result
	for i, arg := range args {
		path := arg
		// the results file of a scenario file
		if ext := filepath.Ext(arg); ext == ".yaml" || ext == ".yml" {
			path = filepath.Join("results", scenario.Name(arg)+".jsonl")
		}
		rows, err := result.LoadRun(path, "")
		if err != nil {
			return err
		}
		runs[i], args[i] = rows, path
	}
	c, err := result.Compare(args[0], runs[0], args[1], runs[1])
	if err != nil {
		return err
	}
	c.Write(os.Stdout)
	return nil
}
