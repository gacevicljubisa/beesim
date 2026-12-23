package result_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/result"
)

// summary returns the text of the summary of one run.
func summary(rows ...result.Result) string {
	var out bytes.Buffer
	result.WriteSummary(&out, rows)
	return out.String()
}

func TestSummaryTables(t *testing.T) {
	t.Parallel()

	seed := func(seed int64, repeated, synced float64) result.Result {
		r := withOrigin("a", seed, "v2")
		r.Nodes[0].Attrs = []result.Field{field("radius", "6")}
		r.Nodes[0].Metrics = result.Metrics{"synced": synced}
		r.Measured = append(r.Measured, result.Value{Name: "repeated", Value: repeated})
		return r
	}
	// the seeds are not in order, the table sorts them
	out := summary(seed(2, 7, 300), seed(1, 4, 100))

	wantTexts(t, out, "BEE METRICS OF THE ORIGIN, per batch", "BEE METRICS OF ALL NODE GROUPS, per batch")
	for _, want := range []string{
		"scenario s (simulator batchsim), run a",
		"setup size 100",
		"origin candidate = v2, light node",
		"group version bee nodes radius",
		"all candidate v1 5 6",
		"MEASURED BY THE SIMULATOR seed 1 seed 2",
		"missing 0 0", // a measured value is shown when it is zero too
		"repeated 4 7",
		"sent 2 2",
		"synced 10 30",
	} {
		wantLine(t, out, want)
	}
}

func TestSummaryStoppedEarly(t *testing.T) {
	t.Parallel()

	stopped := batches("a", 2)
	stopped.Stopped = "a stop rule"
	out := summary(batches("a", 1), stopped)
	wantTexts(t, out, "\n  note     seed 2 stopped early: a stop rule\n")
	// a seed that did not stop is not named
	if got := strings.Count(out, "stopped early"); got != 1 {
		t.Errorf("%d notes, want 1 in:\n%s", got, out)
	}
}
