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

// pushsyncRun returns a result with the main settings of pushsync. radius is
// the text of the radius of all the nodes.
func pushsyncRun(run, fullNodes, radius string, groups ...result.NodeSet) result.Result {
	r := batches(run, 1,
		must("full-nodes", fullNodes), must("radius", "4"), must("load.kind", "upload"), must("load.chunks", "10"),
		field("nodes.radius", radius), field("model.credit", "discrete"))
	r.Simulator, r.Nodes = "pushsync", groups
	return r
}

func group(name string, count int, bee string) result.NodeSet {
	return result.NodeSet{Name: name, Count: count, Version: bee, Bee: bee, Metrics: result.Metrics{"sent": 10}}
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

	const notChecked = "only one of the runs has these settings"
	var (
		base     = batches("a", 1, must("size", "100"), field("speed", "fast"))
		baseline = pushsyncRun("baseline", "100", "100 x 4", group("old", 100, "v1"))
	)
	for _, tc := range []struct {
		name        string
		base, other result.Result
		want        []string // the texts of the only note; nil: no note
	}{
		{
			name: "equal settings", base: base,
			other: batches("b", 1, must("size", "100"), field("speed", "fast")),
		},
		{
			name: "another value", base: base,
			other: batches("b", 1, must("size", "100"), field("speed", "slow")),
			want:  []string{"speed is not the same", "fast", "slow"},
		},
		{
			name: "settings of only one run", base: base,
			other: batches("b", 1, must("size", "100"), field("color", "red"), field("shape", "round")),
			want:  []string{notChecked, "speed", "color", "shape"},
		},
		{
			name: "another version of a role", base: withOrigin("a", 1, "v1"),
			other: withOrigin("b", 1, "v2"),
			want:  []string{"origin", "v1", "v2"},
		},
		{
			name: "a rollout splits a group", base: baseline,
			other: pushsyncRun("rollout", "100", "100 x 4", group("old", 60, "v1"), group("new", 40, "v2")),
		},
		{
			name: "another radius of some nodes", base: baseline,
			other: pushsyncRun("doubling", "100", "60 x 4, 40 x 3", group("old", 60, "v1"), group("new", 40, "v2")),
			want:  []string{"nodes.radius is not the same", "100 x 4", "60 x 4, 40 x 3"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var notes []string
			for line := range strings.SplitSeq(compare(t, []result.Result{tc.base}, []result.Result{tc.other}), "\n") {
				if strings.HasPrefix(line, "note ") {
					notes = append(notes, line)
				}
			}
			wantNotes := 0
			if tc.want != nil {
				wantNotes = 1
			}
			if len(notes) != wantNotes {
				t.Errorf("got %d notes, want %d: %q", len(notes), wantNotes, notes)
			}
			wantTexts(t, strings.Join(notes, "\n"), tc.want...)
		})
	}
}

func TestCompareRefuses(t *testing.T) {
	t.Parallel()

	base := batches("a", 1, must("size", "100"))
	otherSimulator := batches("b", 1, must("size", "100"))
	otherSimulator.Simulator = "othersim"

	for _, tc := range []struct {
		name        string
		base, other result.Result
		want        []string
	}{
		{"another value that must match", base, batches("b", 1, must("size", "200")), []string{"size", "100", "200"}},
		{"no value that must match", base, batches("b", 1), []string{"size", "100", "missing"}},
		{"another simulator", base, otherSimulator, []string{"batchsim", "othersim"}},
		{"no common seed", base, batches("b", 2, must("size", "100")), []string{"no seed in common"}},
		{
			"another number of nodes",
			pushsyncRun("baseline", "100", "100 x 4", group("old", 100, "v1")),
			pushsyncRun("larger", "200", "200 x 4", group("old", 200, "v1")),
			[]string{"full-nodes", "100", "200"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			base, other := []result.Result{tc.base}, []result.Result{tc.other}
			_, err := result.Compare("base", base, "new", other)
			testutil.WantError(t, err, tc.want...)
			_, err = result.Compare("base", other, "new", base)
			testutil.WantError(t, err, tc.want...)
		})
	}
}
