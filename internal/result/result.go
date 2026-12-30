// Package result is the result of a simulator run: its form, the file it is
// kept in, and the tables that show one run or compare two runs. It knows
// nothing about a protocol; a simulator fills a Result with named numbers.
//
// The files of the package:
//
//	result.go   the form of a result, and the results file
//	v1.go       reading the lines from before format 2
//	setup.go    helpers for the setup of a result: the text of its values, and finding a value
//	compare.go  the comparison of two runs
//	exact.go    the comparison of every value of two deterministic runs
//	summary.go  the tables of one run
//	table.go    what the tables share: the columns, the numbers and the order of the names
//
// A simulator writes its setup itself. For pushsync the code is in
// simulators/pushsync/setup.go.
package result

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Format is the version of the form in which a result is written. A line of a
// results file without a format is from before format 2, see v1.go.
const Format = 2

// Result is what one run measured: one scenario with one seed. It is one line
// of a results file.
type Result struct {
	Format    int    `json:"format"`
	Scenario  string `json:"scenario"`
	Simulator string `json:"simulator"`
	// Run is the same for all the lines of one start of the runner.
	Run  string `json:"run"`
	Seed int64  `json:"seed"`
	Time string `json:"time"`
	// Deterministic: the select of Go was not random in the run. A line that
	// does not have it is from a run with the unchanged Go.
	Deterministic bool `json:"deterministic,omitempty"`

	// Setup is what the run simulated, apart from the Bee versions: one named
	// value for each setting, after the default values are set.
	Setup []Field `json:"setup"`
	// Unit is what the run does many times.
	Unit Unit `json:"unit"`
	// Nodes are the sets of nodes of the run, in the order of the tables.
	Nodes []NodeSet `json:"node_sets"`

	// Measured is what the simulator itself counted, in the order in which a
	// table shows it.
	Measured []Value `json:"measured"`
	// Stopped says why the run ended before its work was done. It is empty
	// for a run that did all of it. The values per unit and per node of a
	// stopped run cover only a part of the work.
	Stopped string `json:"stopped,omitempty"`
	// Notes are lines of text for the reader, for example about a node that
	// did something many times.
	Notes []string `json:"notes,omitempty"`

	WallSeconds float64 `json:"wall_seconds"`
}

// Field is a named value of the setup of a run or of a set of nodes.
type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	// MustMatch: two results with different values cannot be compared.
	MustMatch bool `json:"must_match,omitempty"`
}

// Unit is what a run does many times. A table "per <name>" divides by Count,
// so Count must be above 0.
type Unit struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// NodeSet is a number of nodes of one kind: a node group of the scenario, or
// nodes with a role of their own.
type NodeSet struct {
	Name string `json:"name"`
	// Role is empty for a node group. A set with a role has its own tables
	// and is not a part of the sum over all node groups. A result has at
	// most one set for each role.
	Role  string `json:"role,omitempty"`
	Count int    `json:"count"`
	// Version is the name of the Bee version in the scenario, Bee the tag,
	// commit or folder behind the name.
	Version string `json:"version"`
	Bee     string `json:"bee"`
	// Attrs are more columns of the table of the node sets. A comparison
	// shows them and does not use them.
	Attrs []Field `json:"attrs,omitempty"`
	// Metrics is the sum over the nodes of the set.
	Metrics Metrics `json:"metrics"`
}

// Value is one number that a simulator measured.
type Value struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	// Failure marks the count of something that went wrong. A comparison
	// warns when it is higher than in the baseline.
	Failure bool `json:"failure,omitempty"`
}

// Metrics are the metrics that the Bee code of a node exports, by name. A
// name has the labels of the metric: receipt_depth{depth="9"}.
type Metrics map[string]float64

// add adds the values of o to m.
func (m Metrics) add(o Metrics) {
	for k, v := range o {
		m[k] += v
	}
}

// Total is the sum of the metric over all the values of its labels.
func (m Metrics) Total(name string) float64 {
	var sum float64
	for k, v := range m {
		if k == name || strings.HasPrefix(k, name+"{") {
			sum += v
		}
	}
	return sum
}

// allNodes is the sum of the metrics of all the node groups: the sets
// without a role.
func (r Result) allNodes() Metrics {
	sum := make(Metrics)
	for _, g := range r.groups() {
		sum.add(g.Metrics)
	}
	return sum
}

// groups returns the sets of nodes without a role.
func (r Result) groups() []NodeSet {
	var groups []NodeSet
	for _, set := range r.Nodes {
		if set.Role == "" {
			groups = append(groups, set)
		}
	}
	return groups
}

func (r Result) withRole(role string) (NodeSet, bool) {
	for _, set := range r.Nodes {
		if set.Role == role {
			return set, true
		}
	}
	return NodeSet{}, false
}

func (r Result) group(name string) (NodeSet, bool) {
	for _, set := range r.Nodes {
		if set.Role == "" && set.Name == name {
			return set, true
		}
	}
	return NodeSet{}, false
}

// Append adds the result as one line to the file.
func Append(path string, r Result) error {
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Load reads all the results of a file.
func Load(path string) ([]Result, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Result
	for n, line := range bytes.Split(b, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		r, err := parseLine(line)
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, n+1, err)
		}
		out = append(out, r)
	}
	return out, nil
}

// parseLine reads one line of a results file, of format 2 or from before it.
func parseLine(line []byte) (Result, error) {
	var version struct {
		Format *int `json:"format"`
	}
	if err := json.Unmarshal(line, &version); err != nil {
		return Result{}, err
	}
	if version.Format == nil {
		return parseV1(line)
	}
	if *version.Format != Format {
		return Result{}, fmt.Errorf("format %d: the file was written by a newer beesim, this one reads format %d", *version.Format, Format)
	}
	var r Result
	err := json.Unmarshal(line, &r)
	return r, err
}

// LoadRun reads the results of one run from a file: the run with the id, or
// the last run of the file when the id is empty.
func LoadRun(path, run string) ([]Result, error) {
	all, err := Load(path)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("%s has no results", path)
	}
	if run == "" {
		run = all[len(all)-1].Run
	}
	var out []Result
	for _, r := range all {
		if r.Run == run {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil, errors.New(path + " has no run " + run)
	}
	return out, nil
}
