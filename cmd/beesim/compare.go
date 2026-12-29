package main

import (
	"errors"
	"flag"
	"os"
	"path/filepath"

	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// compare prints the differences between the last runs of two results files.
// With -exact it returns an error when there is one.
func compare(args []string) error {
	flags := flag.NewFlagSet("compare", flag.ContinueOnError)
	exact := flags.Bool("exact", false, "compare every value of two deterministic runs, without rounding")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 2 {
		return errors.New("compare needs two results files: the baseline and the new run")
	}
	baseLabel, base, err := loadLastRun(flags.Arg(0))
	if err != nil {
		return err
	}
	newLabel, other, err := loadLastRun(flags.Arg(1))
	if err != nil {
		return err
	}
	if *exact {
		c, err := result.CompareExact(baseLabel, base, newLabel, other)
		if err != nil {
			return err
		}
		c.Write(os.Stdout)
		return c.Err()
	}
	c, err := result.Compare(baseLabel, base, newLabel, other)
	if err != nil {
		return err
	}
	c.Write(os.Stdout)
	return nil
}

// loadLastRun reads the last run of an argument of compare: a results file, or
// a scenario file that stands for its default results file. The label names
// the results file in the tables.
func loadLastRun(arg string) (label string, rows []result.Result, err error) {
	label, path := arg, arg
	if ext := filepath.Ext(arg); ext == ".yaml" || ext == ".yml" {
		root, err := repoRoot()
		if err != nil {
			return "", nil, err
		}
		label = defaultResults(scenario.Name(arg))
		path = filepath.Join(root, label)
	}
	rows, err = result.LoadRun(path, "")
	return label, rows, err
}
