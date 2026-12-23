package beecode

import (
	"maps"
	"slices"
	"testing"
)

func TestLoadSimulator(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFiles(t, root, map[string]string{"simulators/pushsync/simulator.yaml": validSimulator})
	sim, err := LoadSimulator(root, "pushsync")
	if err != nil {
		t.Fatal(err)
	}
	if sim.Name != "pushsync" {
		t.Errorf("name: got %q, want the name of the folder", sim.Name)
	}
	if sim.About != "a simulator for the test" {
		t.Errorf("about: got %q", sim.About)
	}
	if want := []string{"pkg/pushsync"}; !slices.Equal(sim.BeePackages, want) {
		t.Errorf("bee-packages: got %q, want %q", sim.BeePackages, want)
	}
	want := []Trait{{
		Name:     "OldNew",
		About:    "New has one more argument",
		File:     "pkg/pushsync/pushsync.go",
		Contains: "tolerance uint8,",
	}}
	if !slices.Equal(sim.Traits, want) {
		t.Errorf("traits: got %+v, want %+v", sim.Traits, want)
	}
}

func TestTraits(t *testing.T) {
	t.Parallel()

	beeDir := t.TempDir()
	writeFiles(t, beeDir, map[string]string{"pkg/p/p.go": "func New(tolerance uint8,\n"})
	got, err := readTraits(beeDir, []Trait{
		{Name: "Old", File: "pkg/p/p.go", Contains: "tolerance uint8,"},
		{Name: "Other", File: "pkg/p/p.go", Contains: "something else"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// a template stops at a trait that is not in the map, so "Other" must be in it
	if want := map[string]bool{"Old": true, "Other": false}; !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLocalDirIgnoresTagNamedFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFiles(t, root, map[string]string{"v2.8.5/file.txt": "x"})
	if dir, ok := localDirFrom(root, "v2.8.5"); ok {
		t.Errorf("tag v2.8.5 matched folder %q", dir)
	}
	if _, ok := localDirFrom(root, "./v2.8.5"); !ok {
		t.Error("explicit ./v2.8.5 did not match")
	}
}
