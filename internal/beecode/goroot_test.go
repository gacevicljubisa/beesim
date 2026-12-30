package beecode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/testutil"
)

func TestCopyGo(t *testing.T) {
	t.Parallel()

	const (
		original = "package runtime\n\t\t" + randomSelect + "\n"
		changed  = "package runtime\n\t\t" + orderedSelect + "\n"
	)
	source, root := t.TempDir(), t.TempDir()
	// src is a link to another folder, as some systems install Go
	real := t.TempDir()
	writeFiles(t, real, map[string]string{"runtime/select.go": original})
	if err := os.Symlink(real, filepath.Join(source, "src")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, source, map[string]string{"bin/go": "go"})
	// the toolchains in the module cache are read-only
	readOnly := []string{filepath.Join(source, "bin", "go"), filepath.Join(source, "bin")}
	for _, path := range readOnly {
		if err := os.Chmod(path, 0o555); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = os.Chmod(readOnly[1], 0o755) })

	writeFiles(t, root, map[string]string{buildDir + "/go.mod": "generated"})
	dir := filepath.Join(root, buildDir)
	goroot, err := copyGo(dir, source, "go1.2.3 X:exp")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "goroot-go1.2.3-X-exp"); goroot != want {
		t.Errorf("folder: got %s, want %s", goroot, want)
	}
	wantFile(t, filepath.Join(goroot, selectFile), changed)
	wantFile(t, filepath.Join(source, selectFile), original)
	if info, err := os.Stat(filepath.Join(goroot, "bin", "go")); err != nil || info.Mode().Perm()&0o700 != 0o700 {
		t.Errorf("bin/go of the copy must be writable and executable: %v, %v", info, err)
	}

	// the next run removes the generated files and uses the copy again
	writeFiles(t, goroot, map[string]string{"marker": "first copy"})
	if err := cleanGenerated(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); !os.IsNotExist(err) {
		t.Errorf("go.mod is still there: %v", err)
	}
	if _, err := copyGo(dir, source, "go1.2.3 X:exp"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(goroot, "marker"), "first copy")

	if err := Clean(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the build folder is still there: %v", err)
	}
}

func TestOrderSelectNeedsTheLineOnce(t *testing.T) {
	t.Parallel()

	for _, n := range []int{0, 2} {
		_, err := orderSelect([]byte(strings.Repeat(randomSelect+"\n", n)))
		testutil.WantError(t, err, randomSelect, "does not support this Go version")
	}
}
