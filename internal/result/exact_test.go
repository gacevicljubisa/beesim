package result_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/testutil"
)

// exactRun returns a deterministic run with one result for each seed. edit can
// change the results.
func exactRun(id string, edit func(*result.Result), seeds ...int64) []result.Result {
	var rows []result.Result
	for _, seed := range seeds {
		r := withOrigin(id, seed, "v1")
		r.Deterministic = true
		r.Nodes[0].Metrics[`depth{depth="9"}`] = 7
		if edit != nil {
			edit(&r)
		}
		rows = append(rows, r)
	}
	return rows
}

func TestCompareExact(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		edit  func(*result.Result)
		seeds []int64
		// the line of the only difference; empty when the runs are identical
		want string
		note string
	}{
		{name: "identical, seeds in another order", seeds: []int64{2, 1}},
		{name: "what is not compared", seeds: []int64{1, 2}, edit: func(r *result.Result) {
			r.WallSeconds, r.Time, r.Nodes[0].Bee = 9, "now", "v2"
		}},
		{name: "last digit of a measured value", seeds: []int64{1, 2}, edit: func(r *result.Result) {
			if r.Seed == 2 {
				r.Measured[0].Value = 5e-324
			}
		}, want: "2 missing 0 5e-324"},
		{name: "metric of the origin", seeds: []int64{1, 2}, edit: func(r *result.Result) {
			if r.Seed == 1 {
				r.Nodes[1].Metrics["sent"] = 20.000000000000004
			}
		}, want: "1 origin: sent 20 20.000000000000004"},
		{name: "label that was not counted", seeds: []int64{1, 2}, edit: func(r *result.Result) {
			if r.Seed == 1 {
				delete(r.Nodes[0].Metrics, `depth{depth="9"}`)
			}
		}, want: `1 all: depth{depth="9"} 7 missing`},
		{name: "metric of only one Bee version", seeds: []int64{1, 2}, edit: func(r *result.Result) {
			r.Nodes[0].Metrics["added"] = 3
		}, note: "note added is not compared: only the Bee code of the new run has this metric"},
		{name: "missing seed", seeds: []int64{1}, want: "2 the seed present missing"},
		{name: "added seed", seeds: []int64{1, 2, 3}, want: "3 the seed missing present"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := result.CompareExact("base", exactRun("a", nil, 1, 2), "new", exactRun("b", tc.edit, tc.seeds...))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			c.Write(&out)
			if tc.note != "" {
				wantLine(t, out.String(), tc.note)
			}
			if tc.want == "" {
				wantTexts(t, out.String(), "identical: 8 values in 2 seeds")
				if err := c.Err(); err != nil {
					t.Errorf("Err() = %v, want nil", err)
				}
				return
			}
			wantLine(t, out.String(), tc.want)
			wantTexts(t, out.String(), ": 1 differences")
			testutil.WantError(t, c.Err(), "not identical")
		})
	}
}

func TestCompareExactRefuses(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		edit func(*result.Result)
		want string
	}{
		{"not deterministic", func(r *result.Result) { r.Deterministic = false }, "not deterministic"},
		{"another setup", func(r *result.Result) { r.Setup = append(r.Setup, field("speed", "slow")) }, "speed"},
		{"another node group", func(r *result.Result) { r.Nodes[0].Count++ }, "node groups"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			good, bad := exactRun("a", nil, 1), exactRun("b", tc.edit, 1)
			_, err := result.CompareExact("base", good, "new", bad)
			testutil.WantError(t, err, tc.want)
			_, err = result.CompareExact("base", bad, "new", good)
			testutil.WantError(t, err, tc.want)
		})
	}
}

func TestCompareWarnsOfAnotherMode(t *testing.T) {
	t.Parallel()

	const warning = "WARNING  the modes are not the same"
	normal, deterministic := []result.Result{batches("a", 1)}, []result.Result{batches("b", 1)}
	deterministic[0].Deterministic = true
	wantTexts(t, compare(t, normal, deterministic), warning)
	if out := compare(t, deterministic, deterministic); strings.Contains(out, warning) {
		t.Errorf("a warning for two runs of the same mode:\n%s", out)
	}
}
