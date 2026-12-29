package result

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// ExactComparison is the differences between two deterministic runs of the same
// work.
type ExactComparison struct {
	baseLabel, newLabel string
	values              int // how many values were compared
	seeds               int // the seeds that both runs have
	differences         []difference
	notes               []string
}

// difference is one value that is not the same in the two runs.
type difference struct {
	seed      int64
	name      string
	base, new string
}

const missing = "missing"

// CompareExact compares every measured value and every Bee metric of every set
// of nodes, seed by seed and without rounding. It does not compare the time, the
// id of the run, the Bee versions, or the texts for the reader (Stopped, Notes).
//
// It returns an error when a run is not deterministic, and when anything in the
// setup is not the same: equal values would then prove nothing.
//
// A seed that only one run has is a difference. A metric that only one run has
// is a difference when it has a label: such a metric appears when it is first
// counted. A metric without a label is always there when the Bee code has it, so
// when it is missing, one Bee version does not have it and there is nothing to
// compare. It becomes a note.
func CompareExact(baseLabel string, base []Result, newLabel string, other []Result) (*ExactComparison, error) {
	if len(base) == 0 || len(other) == 0 {
		return nil, errors.New("a run has no results")
	}
	for _, r := range slices.Concat(base, other) {
		if !r.Deterministic {
			return nil, fmt.Errorf("%s is not deterministic: an exact comparison needs two runs with -deterministic", runName(r))
		}
		if err := checkSameWork(base[0], r); err != nil {
			return nil, fmt.Errorf("the runs are not comparable: %w", err)
		}
	}

	c := &ExactComparison{baseLabel: baseLabel, newLabel: newLabel}
	baseBySeed, newBySeed := bySeed(base), bySeed(other)
	seeds := maps.Clone(baseBySeed)
	maps.Copy(seeds, newBySeed)
	oneSided := make(map[string]string) // metric -> the only run that has it
	for _, seed := range slices.Sorted(maps.Keys(seeds)) {
		b, inBase := baseBySeed[seed]
		o, inNew := newBySeed[seed]
		if !inBase || !inNew {
			c.differences = append(c.differences, difference{seed, "the seed", presence(inBase), presence(inNew)})
			continue
		}
		c.seeds++
		c.compareMeasured(b, o)
		for i := range b.Nodes {
			c.compareMetrics(seed, b.Nodes[i], o.Nodes[i], oneSided)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(oneSided)) {
		c.notes = append(c.notes, fmt.Sprintf("%s is not compared: only the Bee code of %s has this metric", name, oneSided[name]))
	}
	return c, nil
}

func bySeed(rows []Result) map[int64]Result {
	m := make(map[int64]Result, len(rows))
	for _, r := range rows {
		m[r.Seed] = r
	}
	return m
}

func presence(ok bool) string {
	if ok {
		return "present"
	}
	return missing
}

// checkSameWork is checkComparable for all of the setup, the unit and the sets
// of nodes.
func checkSameWork(a, b Result) error {
	if err := checkComparable(a, b); err != nil {
		return err
	}
	for _, name := range settingNames(a, b) {
		av, inA := a.setting(name)
		bv, inB := b.setting(name)
		if inA != inB || av.Value != bv.Value {
			return fmt.Errorf("%s is %s in %s and %s in %s", name, valueOrMissing(av, inA), runName(a), valueOrMissing(bv, inB), runName(b))
		}
	}
	sameSet := func(x, y NodeSet) bool {
		return x.Name == y.Name && x.Role == y.Role && x.Count == y.Count && x.Version == y.Version
	}
	if a.Unit != b.Unit || !slices.EqualFunc(a.Nodes, b.Nodes, sameSet) {
		return fmt.Errorf("the work or the node groups of %s and %s are not the same", runName(a), runName(b))
	}
	return nil
}

func (c *ExactComparison) compareMeasured(b, o Result) {
	values := func(r Result) Metrics {
		m := make(Metrics)
		for _, v := range r.Measured {
			m[v.Name] = v.Value
		}
		return m
	}
	bv, ov := values(b), values(o)
	for _, name := range metricNames(bv, ov) {
		c.compareValue(b.Seed, name, name, bv, ov)
	}
}

// compareMetrics compares the metrics of one set of nodes. A metric that the
// Bee code of only one run has goes to oneSided.
func (c *ExactComparison) compareMetrics(seed int64, b, o NodeSet, oneSided map[string]string) {
	for _, name := range metricNames(b.Metrics, o.Metrics) {
		_, inBase := b.Metrics[name]
		_, inNew := o.Metrics[name]
		if inBase != inNew && !strings.Contains(name, "{") {
			oneSided[name] = "the new run"
			if inBase {
				oneSided[name] = "the baseline"
			}
			continue
		}
		c.compareValue(seed, b.Name+": "+name, name, b.Metrics, o.Metrics)
	}
}

// compareValue adds a difference when the value of name is not the same. title
// names the value for the reader.
func (c *ExactComparison) compareValue(seed int64, title, name string, base, other Metrics) {
	c.values++
	b, inBase := base[name]
	o, inNew := other[name]
	if inBase == inNew && b == o {
		return
	}
	c.differences = append(c.differences, difference{seed, title, fullValue(b, inBase), fullValue(o, inNew)})
}

// fullValue writes all the digits of a value.
func fullValue(v float64, ok bool) string {
	if !ok {
		return missing
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// Err returns an error when the two runs are not identical.
func (c *ExactComparison) Err() error {
	if len(c.differences) == 0 {
		return nil
	}
	return errors.New("the runs are not identical")
}

// Write writes every difference, and the number of them for each seed.
func (c *ExactComparison) Write(w io.Writer) {
	fmt.Fprintf(w, "BASELINE %s\nNEW      %s\n", c.baseLabel, c.newLabel)
	for _, n := range c.notes {
		fmt.Fprintf(w, "note     %s\n", n)
	}
	if len(c.differences) == 0 {
		fmt.Fprintf(w, "identical: %d values in %d seeds\n", c.values, c.seeds)
		return
	}
	t := &table{textColumns: 1}
	t.add("seed", "value", "baseline", "new")
	perSeed := make(map[int64]int)
	for _, d := range c.differences {
		t.add(strconv.FormatInt(d.seed, 10), d.name, d.base, d.new)
		perSeed[d.seed]++
	}
	fmt.Fprintln(w)
	t.write(w)
	fmt.Fprintln(w)
	for _, seed := range slices.Sorted(maps.Keys(perSeed)) {
		fmt.Fprintf(w, "seed %d: %d differences\n", seed, perSeed[seed])
	}
}
