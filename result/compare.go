package result

import (
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Comparison is two runs with the same network and load, paired by seed.
type Comparison struct {
	baseLabel, newLabel string
	// base[i] and other[i] have the same seed
	base, other []Result
	notes       []string
}

// Compare pairs the results of a baseline run and of a new run by seed. It
// returns an error when the two runs do not have the same number of nodes,
// radius, load or number of chunks, or when they share no seed: a difference
// between them would then not come from the Bee versions.
func Compare(baseLabel string, base []Result, newLabel string, other []Result) (*Comparison, error) {
	if len(base) == 0 || len(other) == 0 {
		return nil, errors.New("a run has no results")
	}
	for _, r := range append(append([]Result(nil), base...), other...) {
		b := base[0]
		if r.Nodes != b.Nodes || r.Radius != b.Radius || r.Load != b.Load || r.Chunks != b.Chunks {
			return nil, fmt.Errorf("the runs are not comparable: %s has %s, %s has %s", b.Scenario, network(b), r.Scenario, network(r))
		}
	}
	c := &Comparison{baseLabel: baseLabel, newLabel: newLabel}
	bySeed := make(map[int64]Result)
	for _, r := range other {
		bySeed[r.Seed] = r
	}
	for _, b := range base {
		if o, ok := bySeed[b.Seed]; ok {
			c.base, c.other = append(c.base, b), append(c.other, o)
		}
	}
	if len(c.base) == 0 {
		return nil, errors.New("the runs are not comparable: they have no seed in common")
	}
	sort.Sort(bySeedOrder{c})
	if len(c.base) < len(base) || len(c.base) < len(other) {
		c.notes = append(c.notes, fmt.Sprintf("only the %d seeds that both runs have are compared", len(c.base)))
	}
	if b, o := c.base[0].Origin, c.other[0].Origin; b.Bee != o.Bee || b.FullNode != o.FullNode {
		c.notes = append(c.notes, fmt.Sprintf("the origin is not the same (%s and %s): the values of the origin, the shallow receipts among them, also show that difference", b.Bee, o.Bee))
	}
	return c, nil
}

type bySeedOrder struct{ c *Comparison }

func (s bySeedOrder) Len() int           { return len(s.c.base) }
func (s bySeedOrder) Less(a, b int) bool { return s.c.base[a].Seed < s.c.base[b].Seed }
func (s bySeedOrder) Swap(a, b int) {
	s.c.base[a], s.c.base[b] = s.c.base[b], s.c.base[a]
	s.c.other[a], s.c.other[b] = s.c.other[b], s.c.other[a]
}

// Write writes the comparison as tables. A value is the mean over the seeds.
// The last column counts the seeds in which the new run is higher and lower
// than the baseline.
func (c *Comparison) Write(w io.Writer) {
	b, o := c.base[0], c.other[0]
	fmt.Fprintf(w, "BASELINE %s: scenario %s, run %s\n", c.baseLabel, b.Scenario, b.Run)
	writeSetup(w, b)
	fmt.Fprintf(w, "NEW      %s: scenario %s, run %s\n", c.newLabel, o.Scenario, o.Run)
	writeSetup(w, o)
	var seeds strings.Builder
	for _, r := range c.base {
		seeds.WriteString(" " + strconv.FormatInt(r.Seed, 10))
	}
	fmt.Fprintf(w, "network  %s; seeds%s\n", network(b), seeds.String())
	for _, n := range c.notes {
		fmt.Fprintf(w, "note     %s\n", n)
	}
	for _, side := range []struct {
		name string
		rows []Result
	}{{"the baseline", c.base}, {"the new run", c.other}} {
		var stopped int
		for _, r := range side.rows {
			if r.Stopped != "" {
				stopped++
			}
		}
		if stopped > 0 {
			fmt.Fprintf(w, "note     %s stopped early in %d of %d seeds: its values per chunk and per node cover only a part of the load\n", side.name, stopped, len(side.rows))
		}
	}

	var measured []string
	failure := make(map[string]bool)
	for _, r := range []Result{b, o} {
		for _, v := range r.Measured {
			if _, ok := failure[v.Name]; !ok {
				measured = append(measured, v.Name)
			}
			failure[v.Name] = v.Failure
		}
	}
	get := func(r Result, name string) float64 {
		v, _ := r.Get(name)
		return v
	}
	c.section(w, "MEASURED BY THE SIMULATOR", measured, get, true)
	for _, name := range measured {
		if !failure[name] {
			continue
		}
		if higher, _ := c.direction(name, get); higher > 0 {
			fmt.Fprintf(w, "WARNING  %s is higher than in the baseline in %d of %d seeds\n", name, higher, len(c.base))
		}
	}

	var origin, nodes []Metrics
	for i := range c.base {
		origin = append(origin, c.base[i].Origin.Metrics, c.other[i].Origin.Metrics)
		nodes = append(nodes, c.base[i].AllNodes(), c.other[i].AllNodes())
	}
	c.section(w, "BEE METRICS OF THE ORIGIN, per chunk", metricNames(origin...), func(r Result, name string) float64 {
		return r.Origin.Metrics[name] / float64(r.Chunks)
	}, false)
	c.section(w, "BEE METRICS OF ALL FULL NODES, per chunk", metricNames(nodes...), func(r Result, name string) float64 {
		return r.AllNodes()[name] / float64(r.Chunks)
	}, false)
	c.groups(w, metricNames(nodes...))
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
func (c *Comparison) section(w io.Writer, title string, names []string, get func(Result, string) float64, all bool) {
	t := &table{}
	t.add(title, "baseline", "new", "diff", "diff %", "seeds higher/lower")
	for _, name := range names {
		var bs, ns []float64
		for i := range c.base {
			bs, ns = append(bs, get(c.base[i], name)), append(ns, get(c.other[i], name))
		}
		bm, om := mean(bs), mean(ns)
		if bm == 0 && om == 0 && !all {
			continue
		}
		diff := om - bm
		if same(bm, om) {
			diff = 0
		}
		pct := ""
		if bm != 0 {
			pct = strconv.FormatFloat(diff/bm*100+0, 'f', 1, 64)
		}
		higher, lower := c.direction(name, get)
		t.add(name, num(bm), num(om), num(diff), pct, fmt.Sprintf("%d/%d", higher, lower))
	}
	if len(t.rows) > 1 {
		fmt.Fprintln(w)
		t.write(w)
	}
}

// groups writes the metrics of every node group of the two runs, per node of
// the group. The groups of the two runs can differ, so there is no column
// with a difference.
func (c *Comparison) groups(w io.Writer, names []string) {
	t := &table{}
	head := []string{"BEE METRICS BY NODE GROUP, per node"}
	for _, g := range c.base[0].Groups {
		head = append(head, "baseline:"+g.Name)
	}
	for _, g := range c.other[0].Groups {
		head = append(head, "new:"+g.Name)
	}
	t.add(head...)
	for _, name := range names {
		cells, zero := []string{name}, true
		for _, side := range [][]Result{c.base, c.other} {
			for gi, g := range side[0].Groups {
				var vs []float64
				for _, r := range side {
					vs = append(vs, r.Groups[gi].Metrics[name]/float64(g.Nodes))
				}
				v := mean(vs)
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
