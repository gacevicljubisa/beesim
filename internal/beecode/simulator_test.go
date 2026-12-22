package beecode

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/testutil"
)

// loadSimulator loads a simulator "pushsync" whose simulator.yaml has the content.
func loadSimulator(t *testing.T, content string) (*Simulator, error) {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"simulators/pushsync/simulator.yaml": content})
	return LoadSimulator(root, "pushsync")
}

func TestLoadSimulator(t *testing.T) {
	t.Parallel()

	sim, err := loadSimulator(t, validSimulator)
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

func TestLoadSimulatorInvalid(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, content string
		want          []string
	}{
		{"unknown field", validSimulator + "surprise: 1\n", []string{"surprise"}},
		{"no bee-packages", "about: nothing to copy\n", []string{"bee-packages"}},
		{"empty file", "", []string{"bee-packages"}},
		{"only a comment", "# nothing yet\n", []string{"bee-packages"}},
		{"empty package", "bee-packages: [pkg/p, \"\"]\n", []string{`bee-packages[1]: ""`}},
		{"leading slash", "bee-packages: [/pkg/p]\n", []string{`"/pkg/p"`}},
		{"trailing slash", "bee-packages: [pkg/p/]\n", []string{`"pkg/p/"`}},
		{"two copies in one folder", "bee-packages: [pkg/x/p, pkg/y/p]\n", []string{"bee-packages", "pkg/x/p", "pkg/y/p"}},
		{"trait without a text", "bee-packages: [pkg/p]\ntraits: [{name: Old, file: pkg/p/p.go}]\n", []string{"traits[0]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := loadSimulator(t, tc.content)
			testutil.WantError(t, err, tc.want...)
		})
	}
}

func TestLoadSimulatorUnknown(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"simulators/pushsync/simulator.yaml": validSimulator,
		"simulators/pullsync/simulator.yaml": validSimulator,
		"simulators/notes/readme.txt":        "not a simulator",
	})
	_, err := LoadSimulator(root, "nope")
	testutil.WantError(t, err, `"nope"`, "pullsync, pushsync")
	if strings.Contains(err.Error(), "notes") {
		t.Errorf("error %q has a folder without simulator.yaml", err)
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
