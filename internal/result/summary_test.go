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

func TestSummaryNotes(t *testing.T) {
	t.Parallel()

	withNotes := batches("a", 2)
	withNotes.Notes = []string{"node 7 got a batch 30 times", "node 9 got a batch 20 times"}

	for _, tc := range []struct {
		name string
		rows []result.Result
		want string
	}{
		{
			name: "a seed that stopped early",
			rows: []result.Result{loadLine(t, oldStopped)},
			want: "\n  note     seed 1 stopped early: the network time reached 5m0s, after 305.0 s of network time; 467 of 1500 chunks were not done\n",
		},
		{
			name: "a seed with notes",
			rows: []result.Result{batches("a", 1), withNotes},
			want: "\nnotes of seed 2:\n  node 7 got a batch 30 times\n  node 9 got a batch 20 times\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := summary(tc.rows...)
			wantTexts(t, out, tc.want)
			// a seed without a note is not named
			if got := strings.Count(out, "stopped early") + strings.Count(out, "notes of seed"); got != 1 {
				t.Errorf("%d notes, want 1 in:\n%s", got, out)
			}
		})
	}
}
