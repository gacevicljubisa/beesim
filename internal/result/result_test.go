package result_test

import (
	"path/filepath"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/testutil"
)

func TestLoadRun(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "results", "s.jsonl")
	for _, r := range []result.Result{batches("run1", 1), batches("run2", 1), batches("run2", 2)} {
		if err := result.Append(path, r); err != nil {
			t.Fatal(err)
		}
	}
	// without an id it is the last run of the file
	wantRows(t, loadRun(t, path, ""), "run2 seed 1", "run2 seed 2")
	wantRows(t, loadRun(t, path, "run1"), "run1 seed 1")

	_, err := result.LoadRun(path, "run3")
	testutil.WantError(t, err, path, "run3")
}

func TestLoadNewerFormat(t *testing.T) {
	t.Parallel()

	path := writeFile(t, "", `{"format": 3, "run": "a"}`)
	_, err := result.Load(path)
	testutil.WantError(t, err, path, "line 2", "newer beesim")
}

func TestMetricsTotal(t *testing.T) {
	t.Parallel()

	m := result.Metrics{`receipt_depth{depth="9"}`: 2, `receipt_depth{depth="10"}`: 3, "receipt_depth_other": 100}
	if got := m.Total("receipt_depth"); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
