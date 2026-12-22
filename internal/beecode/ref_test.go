package beecode

import (
	"path/filepath"
	"testing"
)

// The test changes HOME and the working folder, so it is not parallel.
func TestLocalDirAndCheckRef(t *testing.T) {
	work, home := t.TempDir(), t.TempDir()
	t.Chdir(work)
	t.Setenv("HOME", home)
	writeFiles(t, work, map[string]string{"bee/go.mod": ""})
	writeFiles(t, home, map[string]string{"x/go.mod": ""})

	// the working folder as the process sees it: a temporary folder can be a link
	here, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ref     string
		dir     string // "" when ref is not a folder
		invalid bool
	}{
		{ref: "v2.8.5"},
		{ref: "./nope", invalid: true},
		{ref: "/nope/nope", invalid: true},
		{ref: "~/nope", invalid: true},
		{ref: "./bee", dir: filepath.Join(here, "bee")},
		{ref: filepath.Join(work, "bee"), dir: filepath.Join(work, "bee")},
		{ref: "~/x", dir: filepath.Join(home, "x")},
	} {
		dir, ok := LocalDir(tc.ref)
		if dir != tc.dir || ok != (tc.dir != "") {
			t.Errorf("LocalDir(%q): got %q, %t, want %q", tc.ref, dir, ok, tc.dir)
		}
		if err := CheckRef(tc.ref); (err != nil) != tc.invalid {
			t.Errorf("CheckRef(%q): got error %v, want an error: %t", tc.ref, err, tc.invalid)
		}
	}
}

// A relative folder of a scenario is relative to the root of the repository,
// and not to the working folder of the process.
func TestLocalDirFromRoot(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFiles(t, root, map[string]string{"bee/go.mod": ""})
	want := filepath.Join(root, "bee")
	if dir, ok := localDirFrom(root, "./bee"); !ok || dir != want {
		t.Errorf("got %q, %t, want %q", dir, ok, want)
	}
}
