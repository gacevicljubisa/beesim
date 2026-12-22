package beecode

import (
	"slices"
	"strings"
	"testing"
)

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
