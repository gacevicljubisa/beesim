package beecode

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/testutil"
)

// Every reference is a folder, so nothing is downloaded.
func TestTraitFileMissing(t *testing.T) {
	t.Parallel()

	const traitFile = "pkg/pushsync/pushsync.go"
	complete, moved := t.TempDir(), t.TempDir()
	writeFiles(t, complete, map[string]string{traitFile: "package pushsync\n"})
	writeFiles(t, moved, map[string]string{"pkg/pushsync/moved.go": "package pushsync\n"})

	for _, tc := range []struct{ name, candidate, other, want string }{
		{name: "candidate", candidate: moved, other: complete, want: "candidate: "},
		{name: "other version", candidate: complete, other: moved, want: "version v283: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeFiles(t, root, map[string]string{
				"go.mod":                              "module example.com/sim\n",
				"go.sum":                              "",
				"simulators/pushsync/simulator.yaml":  validSimulator,
				"simulators/pushsync/version.go.tmpl": "package pushsync\n",
			})
			sim, err := LoadSimulator(root, "pushsync")
			if err != nil {
				t.Fatal(err)
			}
			_, err = Prepare(root, sim, tc.candidate, map[string]string{"v283": tc.other})
			testutil.WantError(t, err, tc.want, traitFile)
		})
	}
}

// A template can use only the packages of bee-packages.
func TestRenderUnknownPackage(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"version.go.tmpl": `import "{{importPath "pkg/puller"}}"`})
	_, err := RenderVersionFile(filepath.Join(dir, "version.go.tmpl"), VersionFile{
		Packages: map[string]string{"pkg/pushsync": "example.com/bee/pkg/pushsync"},
	})
	testutil.WantError(t, err, "version.go.tmpl", "pkg/puller", "bee-packages")
}

func TestOverlayFile(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		generated []string
	}{
		{"no other version", nil},
		{"one version", []string{
			"simulators/pushsync/version_v283_gen.go",
			"simulators/pushsync/versions/v283/pushsync/pushsync.go",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := filepath.Join(t.TempDir(), "with a space")
			writeFiles(t, root, map[string]string{".build/go.mod": ""})
			path, err := writeOverlay(root, tc.generated)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(root, ".build/overlay.json"); path != want {
				t.Errorf("path: got %q, want %q", path, want)
			}

			var got struct{ Replace map[string]string }
			if err := json.Unmarshal([]byte(readFile(t, path)), &got); err != nil {
				t.Fatal(err)
			}
			want := make(map[string]string)
			for _, file := range tc.generated {
				want[filepath.Join(root, file)] = filepath.Join(root, ".build/src", file)
			}
			if got.Replace == nil || !maps.Equal(got.Replace, want) {
				t.Errorf("overlay: got %q, want %q", got.Replace, want)
			}
		})
	}
}

// The simulator of testdata/twopackages runs two Bee packages, and pkg/puller
// imports pkg/pullsync. The copies of another version must use each other and
// compile with the candidate. Both versions are the one in go.mod, so the test
// needs no other Bee code.
func TestTwoPackagesCompile(t *testing.T) {
	if testing.Short() {
		t.Skip("it compiles Bee packages")
	}
	t.Parallel()

	const (
		testdata = "testdata/twopackages/"
		simDir   = "simulators/twopackages/"
	)
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":                   readFile(t, "../../go.mod"),
		"go.sum":                   readFile(t, "../../go.sum"),
		simDir + "simulator.yaml":  readFile(t, testdata+"simulator.yaml"),
		simDir + "version.go.tmpl": readFile(t, testdata+"version.go.tmpl"),
		simDir + "doc.go":          readFile(t, testdata+"doc.go.txt"),
	})
	sim, err := LoadSimulator(root, "twopackages")
	if err != nil {
		t.Fatal(err)
	}
	version, err := output(root, "go", "list", "-m", "-f", "{{.Version}}", beeModule)
	if err != nil {
		t.Fatal(err)
	}
	version = strings.TrimSpace(version)
	build, err := Prepare(root, sim, version, map[string]string{"other": version})
	if err != nil {
		t.Fatal(err)
	}

	const (
		beePackages = "github.com/ethersphere/bee/v2/pkg/"
		copiesDir   = simDir + "versions/other/"
		copies      = "github.com/gacevicljubisa/beesim/" + copiesDir
	)
	puller := readFile(t, generatedPath(root, copiesDir+"puller/puller.go"))
	wantImports(t, puller, copies+"pullsync", copies+"puller/intervalstore")
	if strings.Contains(puller, `"`+beePackages+`pullsync"`) {
		t.Error("the copy of puller.go imports pullsync of the candidate")
	}
	pullsync := readFile(t, generatedPath(root, copiesDir+"pullsync/pullsync.go"))
	wantImports(t, pullsync, beePackages+"pullsync/pb")

	// "go build" has no vet step, so it does not know -vet
	args := slices.DeleteFunc(build.TestArgs(), func(arg string) bool { return arg == "-vet=off" })
	args = append(append([]string{"build"}, args...), "./"+simDir+"...")
	if _, err := output(root, "go", args...); err != nil {
		t.Fatal(err)
	}
}

// wantImports fails unless the Go code has every one of the import paths.
func wantImports(t *testing.T, code string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if !strings.Contains(code, `"`+path+`"`) {
			t.Errorf("the code does not import %s", path)
		}
	}
}
