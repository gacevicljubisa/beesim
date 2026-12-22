package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gacevicljubisa/beesim/result"
	"github.com/gacevicljubisa/beesim/scenario"
)

const selfModule = "github.com/gacevicljubisa/beesim"

// run runs one scenario file:
//
//  1. read and check the scenario
//  2. prepare the Bee code of its versions (versions.go)
//  3. start the simulator, a Go test, with the scenario
//  4. print the results of the run
func run(args []string) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	candidate := flags.String("candidate", "", "the Bee code of the candidate, in place of bee.candidate of the scenario file")
	out := flags.String("o", "", "results file (default results/<scenario name>.jsonl)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("run needs one scenario file")
	}
	// the paths of the command line are relative to the folder of the caller
	path, err := filepath.Abs(flags.Arg(0))
	if err != nil {
		return err
	}
	if *out != "" {
		if *out, err = filepath.Abs(*out); err != nil {
			return err
		}
	}
	if err := checkRef(*candidate); err != nil {
		return fmt.Errorf("-candidate: %w", err)
	}
	if dir, ok := localDir(*candidate); ok {
		*candidate = dir
	}

	return inRepository(func() error {
		sc, err := scenario.LoadFile(path)
		if err != nil {
			return err
		}
		sim, ok := simulators[sc.Simulator]
		if !ok {
			return fmt.Errorf("no simulator %q", sc.Simulator)
		}
		if *candidate != "" {
			sc.Bee.Candidate = *candidate
		}
		if *out == "" {
			if *out, err = filepath.Abs(filepath.Join("results", scenario.Name(path)+".jsonl")); err != nil {
				return err
			}
		}

		fmt.Printf("preparing Bee versions of %s\n", scenario.Name(path))
		label, err := prepare(sc, sim)
		if err != nil {
			return fmt.Errorf("prepare Bee versions: %w", err)
		}

		id := time.Now().UTC().Format("20060102T150405Z")
		test := exec.Command("go", "test", "-modfile="+modFile, "./"+sc.Simulator+"/", "-run", "^TestScenario$", "-count=1", "-v", "-timeout", "3h")
		test.Env = append(os.Environ(), "BEESIM_SCENARIO="+path, "BEESIM_RESULTS="+*out, "BEESIM_RUN="+id, "BEESIM_CANDIDATE="+label)
		test.Stdout, test.Stderr = os.Stdout, os.Stderr
		if err := test.Run(); err != nil {
			return fmt.Errorf("simulator: %w", err)
		}

		rows, err := result.LoadRun(*out, id)
		if err != nil {
			return err
		}
		fmt.Println()
		result.WriteSummary(os.Stdout, rows)
		fmt.Printf("\nresults file: %s\n", *out)
		return nil
	})
}

// inRepository calls f in the root folder of the beesim repository.
func inRepository(f func() error) error {
	out, err := output("go", "list", "-m", "-f", "{{.Path}} {{.Dir}}")
	if err != nil {
		return errors.New("run this command in the beesim repository")
	}
	module, dir, _ := strings.Cut(strings.TrimSpace(out), " ")
	if module != selfModule {
		return errors.New("run this command in the beesim repository")
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return f()
}
