package result

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Comparison is two runs of the same work, paired by seed.
type Comparison struct {
	baseLabel, newLabel string
	// base[i] and other[i] have the same seed
	base, other []Result
	notes       []string
}

// Compare pairs the results of a baseline run and of a new run by seed. It
// returns an error when the two runs are of different simulators, when a
// value of the setup that must match does not, or when they share no seed: a
// difference between them would then not come from the Bee versions. Every
// other difference in the setup becomes a note.
func Compare(baseLabel string, base []Result, newLabel string, other []Result) (*Comparison, error) {
	if len(base) == 0 || len(other) == 0 {
		return nil, errors.New("a run has no results")
	}
	for _, r := range slices.Concat(base, other) {
		if r.Unit.Count <= 0 {
			return nil, fmt.Errorf("unit count is %d in %s, must be positive", r.Unit.Count, runName(r))
		}
		if err := checkComparable(base[0], r); err != nil {
			return nil, fmt.Errorf("the runs are not comparable: %w", err)
		}
	}
	pairs := pairBySeed(base, other)
	if len(pairs) == 0 {
		return nil, errors.New("the runs are not comparable: they have no seed in common")
	}
	c := &Comparison{baseLabel: baseLabel, newLabel: newLabel}
	for _, p := range pairs {
		c.base, c.other = append(c.base, p.base), append(c.other, p.other)
	}
	if len(c.base) < len(base) || len(c.base) < len(other) {
		c.notes = append(c.notes, fmt.Sprintf("only the %d seeds that both runs have are compared", len(c.base)))
	}
	c.notes = append(c.notes, roleNotes(c.base[0], c.other[0])...)
	c.notes = append(c.notes, setupNotes(c.base[0], c.other[0])...)
	return c, nil
}

// seedPair is the results of the two runs for one seed.
type seedPair struct{ base, other Result }

// pairBySeed returns a pair for every seed that both runs have, sorted by seed.
func pairBySeed(base, other []Result) []seedPair {
	bySeed := make(map[int64]Result)
	for _, r := range other {
		bySeed[r.Seed] = r
	}
	var pairs []seedPair
	for _, b := range base {
		if o, ok := bySeed[b.Seed]; ok {
			pairs = append(pairs, seedPair{base: b, other: o})
		}
	}
	slices.SortFunc(pairs, func(a, b seedPair) int { return cmp.Compare(a.base.Seed, b.base.Seed) })
	return pairs
}

// checkComparable returns an error when the results are of different
// simulators, or when a value that must match is different or missing in one.
func checkComparable(a, b Result) error {
	if a.Simulator != b.Simulator {
		return fmt.Errorf("the simulator is %s in %s and %s in %s", a.Simulator, runName(a), b.Simulator, runName(b))
	}
	for _, name := range settingNames(a, b) {
		av, inA := a.setting(name)
		bv, inB := b.setting(name)
		mustMatch := av.MustMatch || bv.MustMatch
		if mustMatch && (inA != inB || av.Value != bv.Value) {
			return fmt.Errorf("%s is %s in %s and %s in %s", name, valueOrMissing(av, inA), runName(a), valueOrMissing(bv, inB), runName(b))
		}
	}
	return nil
}

// runName names a run for an error. Two runs can be of the same scenario.
func runName(r Result) string {
	return fmt.Sprintf("%s (run %s)", r.Scenario, r.Run)
}

// mode names the mode of a run for the reader.
func (r Result) mode() string {
	if r.Deterministic {
		return "deterministic"
	}
	return "not deterministic"
}

func valueOrMissing(f Field, ok bool) string {
	if !ok {
		return "missing"
	}
	return strconv.Quote(f.Value)
}

// roleNotes returns a note for every role whose nodes run another Bee version
// in the new run.
func roleNotes(base, other Result) []string {
	var notes []string
	for _, b := range base.Nodes {
		if b.Role == "" {
			continue
		}
		if o, ok := other.withRole(b.Role); ok && b.Bee != o.Bee {
			notes = append(notes, fmt.Sprintf("the Bee version of the %s is not the same (%s and %s): the values of the %s also show that difference", b.Role, b.Bee, o.Bee, b.Role))
		}
	}
	return notes
}

// setupNotes returns a note for every setting with another value in the new
// run, and one note for all the settings that only one of the runs has.
func setupNotes(base, other Result) []string {
	var notes, unchecked []string
	for _, name := range settingNames(base, other) {
		b, inBase := base.setting(name)
		o, inOther := other.setting(name)
		switch {
		case !inBase || !inOther:
			unchecked = append(unchecked, name)
		case b.Value != o.Value:
			notes = append(notes, fmt.Sprintf("%s is not the same: %q in the baseline, %q in the new run", name, b.Value, o.Value))
		}
	}
	if len(unchecked) > 0 {
		notes = append(notes, "only one of the runs has these settings, so they are not checked: "+strings.Join(unchecked, ", "))
	}
	return notes
}

// Write writes the comparison as tables. A value is the mean over the seeds.
// The last column counts the seeds in which the new run is higher and lower
// than the baseline.
func (c *Comparison) Write(w io.Writer) {
	b, o := c.base[0], c.other[0]
	fmt.Fprintf(w, "BASELINE %s: scenario %s, run %s\n", c.baseLabel, b.Scenario, b.Run)
	writeNodeSets(w, b)
	fmt.Fprintf(w, "NEW      %s: scenario %s, run %s\n", c.newLabel, o.Scenario, o.Run)
	writeNodeSets(w, o)
	// the main settings of the two runs are equal, or Compare refuses them
	fmt.Fprintf(w, "setup    %s; seeds", b.mainSettings())
	for _, r := range c.base {
		fmt.Fprintf(w, " %d", r.Seed)
	}
	fmt.Fprintln(w)
	for _, n := range c.notes {
		fmt.Fprintf(w, "note     %s\n", n)
	}
	if b.Deterministic != o.Deterministic {
		fmt.Fprintf(w, "WARNING  the modes are not the same: the baseline is %s, the new run is %s; a difference can come from the mode\n", b.mode(), o.mode())
	}
	writeStopped(w, "the baseline", c.base)
	writeStopped(w, "the new run", c.other)

	c.writeMeasured(w)
	for _, t := range metricTables(slices.Concat(c.base, c.other)) {
		c.section(w, t, false)
	}
	c.writeGroups(w)
}

// writeStopped writes a note when runs of one side stopped early.
func writeStopped(w io.Writer, side string, rows []Result) {
	var stopped int
	for _, r := range rows {
		if r.Stopped != "" {
			stopped++
		}
	}
	if stopped > 0 {
		fmt.Fprintf(w, "note     %s stopped early in %d of %d seeds: its values per %s and per node cover only a part of the work\n", side, stopped, len(rows), rows[0].Unit.Name)
	}
}

// writeMeasured writes the table of the measured values, and a warning for
// every failure that is higher than in the baseline.
func (c *Comparison) writeMeasured(w io.Writer) {
	var measured []string
	failure := make(map[string]bool)
	for _, r := range []Result{c.base[0], c.other[0]} {
		for _, v := range r.Measured {
			if _, ok := failure[v.Name]; !ok {
				measured = append(measured, v.Name)
			}
			failure[v.Name] = failure[v.Name] || v.Failure
		}
	}
	c.section(w, valueTable{title: "MEASURED BY THE SIMULATOR", names: measured, get: measuredValue}, true)
	for _, name := range measured {
		if !failure[name] {
			continue
		}
		if higher, _ := c.direction(name, measuredValue); higher > 0 {
			fmt.Fprintf(w, "WARNING  %s is higher than in the baseline in %d of %d seeds\n", name, higher, len(c.base))
		}
	}
}

// direction counts the seeds in which the new run is higher and lower than
// the baseline.
func (c *Comparison) direction(name string, get func(Result, string) float64) (higher, lower int) {
	for i := range c.base {
		switch bv, ov := get(c.base[i], name), get(c.other[i], name); {
		case same(bv, ov):
		case ov > bv:
			higher++
		case ov < bv:
			lower++
		}
	}
	return higher, lower
}

// same reports whether two values are equal. Sums of times are added in the
// order of the node groups, so two equal sums can differ in their last digits.
func same(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(math.Abs(a), math.Abs(b))
}

// section writes one table with a row for each name. A row whose values are
// all zero is left out, unless all is set.
func (c *Comparison) section(w io.Writer, v valueTable, all bool) {
	t := &table{}
	t.add(v.title, "baseline", "new", "diff", "diff %", "seeds higher/lower")
	for _, name := range v.names {
		baseMean, newMean := meanOf(c.base, name, v.get), meanOf(c.other, name, v.get)
		if baseMean == 0 && newMean == 0 && !all {
			continue
		}
		diff := newMean - baseMean
		if same(baseMean, newMean) {
			diff = 0
		}
		pct := ""
		if baseMean != 0 {
			pct = strconv.FormatFloat(diff/baseMean*100, 'f', 1, 64)
			if pct == "-0.0" {
				pct = "0.0"
			}
		}
		higher, lower := c.direction(name, v.get)
		t.add(name, num(baseMean), num(newMean), num(diff), pct, fmt.Sprintf("%d/%d", higher, lower))
	}
	if len(t.rows) > 1 {
		fmt.Fprintln(w)
		t.write(w)
	}
}

// writeGroups writes the metrics of every node group of the two runs, per node of
// the group. The groups of the two runs can differ, so there is no column
// with a difference.
func (c *Comparison) writeGroups(w io.Writer) {
	t := &table{}
	head := []string{"BEE METRICS BY NODE GROUP, per node"}
	for _, g := range c.base[0].groups() {
		head = append(head, "baseline:"+g.Name)
	}
	for _, g := range c.other[0].groups() {
		head = append(head, "new:"+g.Name)
	}
	t.add(head...)
	var sums []Metrics
	for i := range c.base {
		sums = append(sums, c.base[i].allNodes(), c.other[i].allNodes())
	}
	for _, name := range metricNames(sums...) {
		cells, zero := []string{name}, true
		for _, side := range [][]Result{c.base, c.other} {
			for _, g := range side[0].groups() {
				v := meanOf(side, name, func(r Result, metric string) float64 {
					grp, ok := r.group(g.Name)
					if !ok || grp.Count <= 0 {
						return 0
					}
					return grp.Metrics[metric] / float64(grp.Count)
				})
				zero = zero && v == 0
				cells = append(cells, num(v))
			}
		}
		if !zero {
			t.add(cells...)
		}
	}
	if len(t.rows) > 1 {
		fmt.Fprintln(w)
		t.write(w)
	}
}
