package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/gacevicljubisa/beesim/internal/beecode"
	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/runenv"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// interruptWait is how long an interrupted test may take to end. After that it
// is killed.
const interruptWait = 10 * time.Second

// errInterrupted is the error of a run that Ctrl-C ended.
var errInterrupted = errors.New("the run was interrupted")

// runOptions are the arguments of run. The paths are absolute.
type runOptions struct {
	scenario      string // the scenario file
	candidate     string // a Bee reference, or empty for bee.candidate of the scenario
	results       string // the results file, or empty for the default one
	deterministic bool   // use the Go copy whose select is not random
}

// run runs one scenario file:
//
//  1. read the arguments
//  2. read and check the scenario
//  3. prepare the Bee code of its versions (package beecode)
//     and, for a deterministic run, the copy of Go
//  4. start the simulator, a Go test, with the scenario
//  5. print the results of the run
func run(args []string) error {
	opts, err := parseRunArgs(args)
	if err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	if opts.results == "" {
		opts.results = filepath.Join(root, defaultResults(scenario.Name(opts.scenario)))
	}
	sc, sim, err := loadScenario(root, opts)
	if err != nil {
		return err
	}

	fmt.Printf("preparing Bee versions of %s\n", scenario.Name(opts.scenario))
	build, err := beecode.Prepare(root, sim, sc.Bee.Candidate, sc.Bee.Other)
	if err != nil {
		return fmt.Errorf("prepare Bee versions: %w", err)
	}
	var goroot string
	if opts.deterministic {
		fmt.Println("preparing Go for a deterministic run")
		if goroot, err = beecode.DeterministicGo(root); err != nil {
			return fmt.Errorf("prepare Go for a deterministic run: %w", err)
		}
	}

	id := time.Now().UTC().Format("20060102T150405Z")
	if err := runSimulator(root, sim, build, goroot, opts, id); err != nil {
		return err
	}
	return printSummary(opts.results, id)
}

// parseRunArgs reads the arguments of run. A path is relative to the folder of
// the caller.
func parseRunArgs(args []string) (runOptions, error) {
	var opts runOptions
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	flags.StringVar(&opts.candidate, "candidate", "", "the Bee code of the candidate, in place of bee.candidate of the scenario file")
	flags.StringVar(&opts.results, "o", "", "results file (default results/<scenario name>.jsonl)")
	flags.BoolVar(&opts.deterministic, "deterministic", false, "the same code and seed give the same numbers")
	if err := flags.Parse(args); err != nil {
		return runOptions{}, err
	}
	if flags.NArg() != 1 {
		return runOptions{}, errors.New("run needs one scenario file")
	}

	var err error
	if opts.scenario, err = filepath.Abs(flags.Arg(0)); err != nil {
		return runOptions{}, err
	}
	if opts.results != "" {
		if opts.results, err = filepath.Abs(opts.results); err != nil {
			return runOptions{}, err
		}
	}
	if err := beecode.CheckRef(opts.candidate); err != nil {
		return runOptions{}, fmt.Errorf("-candidate: %w", err)
	}
	if dir, ok := beecode.LocalDir(opts.candidate); ok {
		opts.candidate = dir
	}
	return opts, nil
}

// loadScenario reads the scenario of a run and the description of its
// simulator. The candidate of the options replaces the one of the file.
func loadScenario(root string, opts runOptions) (*scenario.Scenario, *beecode.Simulator, error) {
	sc, err := scenario.LoadFile(opts.scenario)
	if err != nil {
		return nil, nil, err
	}
	sim, err := beecode.LoadSimulator(root, sc.Simulator)
	if err != nil {
		return nil, nil, err
	}
	if opts.candidate != "" {
		sc.Bee.Candidate = opts.candidate
	}
	return sc, sim, nil
}

// runSimulator runs the Go test of the simulator, which writes the results
// with the given run id. goroot is the Go copy of a deterministic run, or empty.
// It returns errInterrupted when Ctrl-C ended the test.
func runSimulator(root string, sim *beecode.Simulator, build *beecode.Build, goroot string, opts runOptions, id string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	args := append([]string{"test"}, build.TestArgs()...)
	args = append(args, "./simulators/"+sim.Name+"/", "-run", "^TestScenario$", "-count=1", "-v", "-timeout", "3h")
	command, env := beecode.GoTool(goroot)
	test := exec.CommandContext(ctx, command, args...)
	// A Ctrl-C in a terminal goes to beesim, to "go test" and to the test
	// binary. An interrupt that is sent to the beesim process alone ends
	// "go test", but it can leave the test binary running until its own
	// timeout: "go test" does not pass the signal on.
	test.Cancel = func() error { return test.Process.Signal(os.Interrupt) }
	test.WaitDelay = interruptWait
	test.Dir = root
	test.Env = append(os.Environ(),
		"GOWORK=off",
		runenv.Scenario+"="+opts.scenario,
		runenv.Results+"="+opts.results,
		runenv.Run+"="+id,
		runenv.Deterministic+"=", // not from the caller
	)
	test.Env = append(test.Env, env...)
	if opts.deterministic {
		test.Env = append(test.Env, runenv.Deterministic+"=1")
	}
	test.Stdout, test.Stderr = os.Stdout, os.Stderr
	err := test.Run()
	if err != nil && ctx.Err() != nil {
		return errInterrupted
	}
	if err != nil {
		return fmt.Errorf("simulator: %w", err)
	}
	return nil
}

func printSummary(file, id string) error {
	rows, err := result.LoadRun(file, id)
	if err != nil {
		return err
	}
	fmt.Println()
	result.WriteSummary(os.Stdout, rows)
	fmt.Printf("\nresults file: %s\n", file)
	return nil
}
