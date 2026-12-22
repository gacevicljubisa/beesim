// Package result is the result of a simulator run: its form, the file it is
// kept in, and the tables that show one run or compare two runs. It knows
// nothing about a protocol; a simulator fills a Result with named numbers.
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

// Result is what one run measured: one scenario with one seed. It is one line
// of a results file.
type Result struct {
	Scenario  string `json:"scenario"`
	Simulator string `json:"simulator"`
	// Run is the same for all the lines of one start of the runner.
	Run  string `json:"run"`
	Seed int64  `json:"seed"`
	Time string `json:"time"`

	// The network and the load. Two results can be compared when these four
	// are the same.
	Nodes  int    `json:"nodes"` // full nodes; the origin is one more node
	Radius uint8  `json:"radius"`
	Load   string `json:"load"`
	Chunks int    `json:"chunks"`

	Origin Origin  `json:"origin"`
	Groups []Group `json:"groups"`

	// Measured is what the simulator itself counted, in the order in which a
	// table shows it.
	Measured []Value `json:"measured"`
	// Stopped says why the run ended before the load was done. It is empty
	// for a run that did its whole load. The values per chunk and per node
	// of a stopped run cover only a part of the load.
	Stopped string `json:"stopped,omitempty"`
	// Notes are lines of text for the reader, for example the path of a
	// chunk that was sent many times.
	Notes []string `json:"notes,omitempty"`

	WallSeconds float64 `json:"wall_seconds"`
}

// Origin is the node that started the load.
type Origin struct {
	// Version is the name of its Bee version in the scenario, Bee the tag,
	// commit or folder behind the name.
	Version  string  `json:"version"`
	Bee      string  `json:"bee"`
	FullNode bool    `json:"full_node"`
	Metrics  Metrics `json:"metrics"`
}

// Group is one node group of the scenario.
type Group struct {
	Name      string `json:"name"`
	Nodes     int    `json:"nodes"`
	Version   string `json:"version"`
	Bee       string `json:"bee"`
	Reachable bool   `json:"reachable"`
	Public    bool   `json:"public"`
	Radius    uint8  `json:"radius"`
	// Metrics is the sum over the nodes of the group.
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

// Add adds the values of o to m.
func (m Metrics) Add(o Metrics) {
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

// AllNodes is the sum of the metrics of all the node groups.
func (r Result) AllNodes() Metrics {
	sum := make(Metrics)
	for _, g := range r.Groups {
		sum.Add(g.Metrics)
	}
	return sum
}

// Get returns the measured value with the name.
func (r Result) Get(name string) (float64, bool) {
	for _, v := range r.Measured {
		if v.Name == name {
			return v.Value, true
		}
	}
	return 0, false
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
		var r Result
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, n+1, err)
		}
		out = append(out, r)
	}
	return out, nil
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
