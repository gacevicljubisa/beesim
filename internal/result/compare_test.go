package result_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/testutil"
)

// compare returns the text of the comparison of two runs.
func compare(t *testing.T, base, other []result.Result) string {
	t.Helper()
	c, err := result.Compare("base", base, "new", other)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	c.Write(&out)
	return out.String()
}

func TestCompare(t *testing.T) {
	t.Parallel()

	row := func(run string, seed int64, notSynced, streams float64, metrics result.Metrics) result.Result {
		r := batches(run, seed, must("size", "100"))
		r.Nodes[0].Metrics = metrics
		r.Measured = []result.Value{
			{Name: "not_synced", Value: notSynced, Failure: true},
			{Name: "streams_per_chunk", Value: streams},
		}
		return r
	}
	base := []result.Result{
		row("a", 1, 0, 10, result.Metrics{`depth{depth="9"}`: 100, `depth{depth="10"}`: 100, "time_sum": 0.1 + 0.2}),
		row("a", 2, 0, 12, result.Metrics{"time_sum": 0.3}),
		row("a", 3, 0, 12, nil),
	}
	other := []result.Result{
		row("b", 2, 1, 11, result.Metrics{"time_sum": 0.3}),
		row("b", 1, 0, 9, result.Metrics{`depth{depth="9"}`: 50, `depth{depth="10"}`: 100, "time_sum": 0.3}),
	}
	other[0].Stopped = "a stop rule"
	out := compare(t, base, other)

	wantTexts(t, out,
		"size 100",
		"seeds 1 2\n",                // seed 3 has no pair
		"only the 2 seeds that both", // and the reader is told
		"WARNING  not_synced is higher than in the baseline in 1 of 2 seeds",
		"the new run stopped early in 1 of 2 seeds",
	)
	// name, baseline, new, diff, diff %, seeds higher/lower
	wantLine(t, out, "streams_per_chunk 11 10 -1 -9.1 0/2")
	// equal sums that differ in the last digit are equal
	wantLine(t, out, "time_sum 0.03 0.03 0 0.0 0/0")
	if nine, ten := strings.Index(out, `depth="9"`), strings.Index(out, `depth="10"`); nine < 0 || nine > ten {
		t.Errorf("depth=\"9\" must come before depth=\"10\" in:\n%s", out)
	}
}

// The two files can have the seeds in another order. Every value is then
// compared with the value of the same seed, and the seeds are shown sorted.
func TestCompareSeedsInAnotherOrder(t *testing.T) {
	t.Parallel()

	// the value of a seed is the seed, so a wrong pair has two values
	run := func(id string, seeds ...int64) []result.Result {
		var rows []result.Result
		for _, seed := range seeds {
			r := batches(id, seed)
			r.Measured[0].Value = float64(seed)
			rows = append(rows, r)
		}
		return rows
	}
	out := compare(t, run("a", 3, 1, 2), run("b", 2, 3, 1))
	wantTexts(t, out, "seeds 1 2 3\n")
	wantLine(t, out, "missing 2 2 0 0.0 0/0")
	if strings.Contains(out, "WARNING") {
		t.Errorf("a warning for equal values:\n%s", out)
	}
}

func TestCompareTables(t *testing.T) {
	t.Parallel()

	const perNode = "BEE METRICS BY NODE GROUP, per node"
	other := withOrigin("b", 1, "v1")
	other.Nodes[0].Metrics["synced"] = 150
	out := compare(t, []result.Result{withOrigin("a", 1, "v1")}, []result.Result{other})
	wantTexts(t, out,
		"BEE METRICS OF THE ORIGIN, per batch",
		"BEE METRICS OF ALL NODE GROUPS, per batch",
		perNode,
	)
	// 100 and 150 of 10 batches, then of the 5 nodes of the group
	wantLine(t, out, "synced 10 15 5 50.0 1/0")
	_, groups, _ := strings.Cut(out, perNode)
	wantLine(t, groups, "synced 20 30")
	// the set with a role is not a part of the sum over the groups
	if got := strings.Count(out, "\nsent "); got != 1 {
		t.Errorf("the metric of the origin is in %d tables, want 1:\n%s", got, out)
	}
}

func TestCompareNotes(t *testing.T) {
	t.Parallel()

	base := batches("a", 1, must("size", "100"), field("speed", "fast"))
	for _, tc := range []struct {
		name  string
		other result.Result
		want  string // the only note
	}{
		{
			"another value", batches("b", 1, must("size", "100"), field("speed", "slow")),
			`speed is not the same: "fast" in the baseline, "slow" in the new run`,
		},
		{
			"settings of only one run", batches("b", 1, must("size", "100"), field("color", "red")),
			"only one of the runs has these settings, so they are not checked: speed, color",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := compare(t, []result.Result{base}, []result.Result{tc.other})
			wantLine(t, out, "note "+tc.want)
			if got := strings.Count(out, "\nnote "); got != 1 {
				t.Errorf("got %d notes, want 1 in:\n%s", got, out)
			}
		})
	}
}

func TestCompareRefuses(t *testing.T) {
	t.Parallel()

	base := batches("a", 1, must("size", "100"))
	otherSimulator := batches("b", 1, must("size", "100"))
	otherSimulator.Simulator = "othersim"

	for _, tc := range []struct {
		name  string
		other result.Result
		want  []string
	}{
		{"another value that must match", batches("b", 1, must("size", "200")), []string{"size", "100", "200"}},
		{"another simulator", otherSimulator, []string{"batchsim", "othersim"}},
		{"no common seed", batches("b", 2, must("size", "100")), []string{"no seed in common"}},
		{"zero unit count", func() result.Result { r := batches("b", 1, must("size", "100")); r.Unit.Count = 0; return r }(), []string{"unit count"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := result.Compare("base", []result.Result{base}, "new", []result.Result{tc.other})
			testutil.WantError(t, err, tc.want...)
		})
	}
}
