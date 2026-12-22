package result

import (
	"fmt"
	"io"
	"sort"
)

// WriteSummary writes the results of one run of a scenario as tables with one
// column for each seed.
func WriteSummary(w io.Writer, rows []Result) {
	if len(rows) == 0 {
		return
	}
	rows = append([]Result(nil), rows...)
	sort.Slice(rows, func(a, b int) bool { return rows[a].Seed < rows[b].Seed })
	first := rows[0]

	fmt.Fprintf(w, "scenario %s (simulator %s), run %s\n", first.Scenario, first.Simulator, first.Run)
	fmt.Fprintf(w, "  network  %s\n", network(first))
	writeSetup(w, first)
	for _, r := range rows {
		if r.Stopped != "" {
			fmt.Fprintf(w, "  note     seed %d stopped early: %s\n", r.Seed, r.Stopped)
		}
	}

	head := []string{""}
	for _, r := range rows {
		head = append(head, fmt.Sprintf("seed %d", r.Seed))
	}
	section := func(title string, names []string, get func(Result, string) float64, all bool) {
		t := &table{}
		head[0] = title
		t.add(head...)
		for _, name := range names {
			cells, zero := []string{name}, true
			for _, r := range rows {
				v := get(r, name)
				zero = zero && v == 0
				cells = append(cells, num(v))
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

	var measured []string
	for _, v := range first.Measured {
		measured = append(measured, v.Name)
	}
	section("MEASURED BY THE SIMULATOR", measured, func(r Result, name string) float64 {
		v, _ := r.Get(name)
		return v
	}, true)

	var origin, nodes []Metrics
	for _, r := range rows {
		origin, nodes = append(origin, r.Origin.Metrics), append(nodes, r.AllNodes())
	}
	section("BEE METRICS OF THE ORIGIN, per chunk", metricNames(origin...), func(r Result, name string) float64 {
		return r.Origin.Metrics[name] / float64(r.Chunks)
	}, false)
	section("BEE METRICS OF ALL FULL NODES, per chunk", metricNames(nodes...), func(r Result, name string) float64 {
		return r.AllNodes()[name] / float64(r.Chunks)
	}, false)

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
