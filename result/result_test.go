package result_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/result"
)

// row returns a result of a network of 100 nodes with one node group.
func row(run string, seed int64, notSynced, streams float64, received result.Metrics) result.Result {
	return result.Result{
		Scenario: "s", Simulator: "pushsync", Run: run, Seed: seed,
		Nodes: 100, Radius: 4, Load: "upload", Chunks: 10,
		Origin: result.Origin{Version: "candidate", Bee: "v1", Metrics: result.Metrics{}},
		Groups: []result.Group{{Name: "all", Nodes: 100, Version: "candidate", Bee: "v1", Metrics: received}},
		Measured: []result.Value{
			{Name: "not_synced", Value: notSynced, Failure: true},
			{Name: "streams_per_chunk", Value: streams},
		},
	}
}

func TestLoadRunTakesTheLastRun(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "results", "s.jsonl")
	for _, r := range []result.Result{row("run1", 1, 0, 10, nil), row("run2", 1, 0, 11, nil), row("run2", 2, 0, 12, nil)} {
		if err := result.Append(path, r); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := result.LoadRun(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Run != "run2" || rows[1].Seed != 2 {
		t.Fatalf("got %+v, want the two lines of run2", rows)
	}
	if rows, err = result.LoadRun(path, "run1"); err != nil || len(rows) != 1 {
		t.Fatalf("run1: got %d lines and error %v, want 1 line", len(rows), err)
	}
	if _, err := result.LoadRun(path, "run3"); err == nil {
		t.Fatal("run3: want an error")
	}
}

func TestMetricsTotal(t *testing.T) {
	t.Parallel()

	m := result.Metrics{`receipt_depth{depth="9"}`: 2, `receipt_depth{depth="10"}`: 3, "receipt_depth_other": 100}
	if got := m.Total("receipt_depth"); got != 5 {
		t.Fatalf("got %v, want 5", got)
	}
}

func TestCompare(t *testing.T) {
	t.Parallel()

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
	c, err := result.Compare("base", base, "new", other)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	c.Write(&buf)
	out := buf.String()

	for _, want := range []string{
		"seeds 1 2\n",                // seed 3 has no pair
		"only the 2 seeds that both", // and the reader is told
		"WARNING  not_synced is higher than in the baseline in 1 of 2 seeds",
		"the new run stopped early in 1 of 2 seeds",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	// name, baseline, new, diff, diff %, seeds higher/lower
	for _, want := range [][]string{
		{"streams_per_chunk", "11", "10", "-1", "-9.1", "0/2"},
		// equal sums that differ in the last digit are equal
		{"time_sum", "0.03", "0.03", "0", "0.0", "0/0"},
	} {
		if got := line(out, want[0]); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("got line %q, want %q in:\n%s", got, want, out)
		}
	}
	if nine, ten := strings.Index(out, `depth="9"`), strings.Index(out, `depth="10"`); nine < 0 || nine > ten {
		t.Errorf(`depth="9" must come before depth="10" in:%s`, "\n"+out)
	}
}

// line returns the cells of the first line of out that starts with name.
func line(out, name string) []string {
	for l := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(l, name+" ") {
			return strings.Fields(l)
		}
	}
	return nil
}

func TestCompareRefusesAnotherNetwork(t *testing.T) {
	t.Parallel()

	other := row("b", 1, 0, 10, nil)
	other.Nodes = 200
	if _, err := result.Compare("base", []result.Result{row("a", 1, 0, 10, nil)}, "new", []result.Result{other}); err == nil {
		t.Fatal("want an error for runs with another number of nodes")
	}
	if _, err := result.Compare("base", []result.Result{row("a", 1, 0, 10, nil)}, "new", []result.Result{row("b", 2, 0, 10, nil)}); err == nil {
		t.Fatal("want an error for runs without a seed in common")
	}
}
