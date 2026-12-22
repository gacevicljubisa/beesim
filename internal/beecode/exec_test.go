package beecode

import (
	"testing"

	"github.com/gacevicljubisa/beesim/internal/testutil"
)

// The Go tool writes notices to standard error, also when a command succeeds.
func TestOutput(t *testing.T) {
	t.Parallel()

	got, err := output(t.TempDir(), "sh", "-c", "echo notice >&2; echo value")
	if err != nil {
		t.Fatal(err)
	}
	if got != "value\n" {
		t.Errorf("got %q, want only the standard output", got)
	}
}

func TestOutputError(t *testing.T) {
	t.Parallel()

	_, err := output(t.TempDir(), "sh", "-c", "echo notice >&2; echo value; exit 3")
	testutil.WantError(t, err, "exit status 3", "notice", "value")
}
