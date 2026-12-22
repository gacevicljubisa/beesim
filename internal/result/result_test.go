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
