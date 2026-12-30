package result

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// WriteSummary writes the results of one run of a scenario as tables with one
// column for each seed.
func WriteSummary(w io.Writer, rows []Result) {
	if len(rows) == 0 {
		return
	}
	rows = slices.Clone(rows)
	slices.SortFunc(rows, func(a, b Result) int { return cmp.Compare(a.Seed, b.Seed) })
	first := rows[0]

	mode := ""
	if first.Deterministic {
		mode = ", " + first.mode()
	}
	fmt.Fprintf(w, "scenario %s (simulator %s), run %s%s\n", first.Scenario, first.Simulator, first.Run, mode)
	fmt.Fprintf(w, "  setup    %s\n", first.mainSettings())
	writeNodeSets(w, first)
	for _, r := range rows {
		if r.Stopped != "" {
			fmt.Fprintf(w, "  note     seed %d stopped early: %s\n", r.Seed, r.Stopped)
		}
	}

	var measured []string
	for _, v := range first.Measured {
		measured = append(measured, v.Name)
	}
	writeSeeds(w, rows, valueTable{title: "MEASURED BY THE SIMULATOR", names: measured, get: measuredValue}, true)
	for _, t := range metricTables(rows) {
		writeSeeds(w, rows, t, false)
	}

	for _, r := range rows {
		if len(r.Notes) == 0 {
			continue
		}
		fmt.Fprintf(w, "\nnotes of seed %d:\n", r.Seed)
		for _, n := range r.Notes {
			fmt.Fprintf(w, "  %s\n", n)
		}
	}
}

// writeSeeds writes one table with a column for each seed. A row whose values
// are all zero is left out, unless all is set.
func writeSeeds(w io.Writer, rows []Result, v valueTable, all bool) {
	t := &table{}
	head := []string{v.title}
	for _, r := range rows {
		head = append(head, fmt.Sprintf("seed %d", r.Seed))
	}
	t.add(head...)
	for _, name := range v.names {
		cells, zero := []string{name}, true
		for _, r := range rows {
			value := v.get(r, name)
			zero = zero && value == 0
			cells = append(cells, num(value))
		}
		if all || !zero {
			t.add(cells...)
		}
	}
	if len(t.rows) > 1 {
		fmt.Fprintln(w)
		t.write(w)
	}
}

// writeNodeSets writes a line for every set with a role and a table of the
// node groups.
func writeNodeSets(w io.Writer, r Result) {
	groups := r.groups()
	for _, set := range r.Nodes {
		if set.Role == "" {
			continue
		}
		about := []string{set.Version + " = " + set.Bee}
		for _, a := range set.Attrs {
			about = append(about, a.Value)
		}
		fmt.Fprintf(w, "  %-7s  %s\n", set.Name, strings.Join(about, ", "))
	}

	var attrs []string
	for _, g := range groups {
		for _, a := range g.Attrs {
			if !slices.Contains(attrs, a.Name) {
				attrs = append(attrs, a.Name)
			}
		}
	}
	t := &table{textColumns: 2}
	t.add(append([]string{"  group", "version", "bee", "nodes"}, attrs...)...)
	for _, g := range groups {
		cells := []string{"  " + g.Name, g.Version, g.Bee, strconv.Itoa(g.Count)}
		for _, name := range attrs {
			cells = append(cells, g.attr(name))
		}
		t.add(cells...)
	}
	t.write(w)
}

// attr returns the value of the attribute, or an empty text.
func (s NodeSet) attr(name string) string {
	for _, a := range s.Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}
