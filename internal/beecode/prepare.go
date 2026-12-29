// Package beecode gets the Bee code of a run ready for the Go compiler.
//
// One Go program can hold only one version of a module. So the candidate of a
// scenario is the Bee module of the program, and every other version is a copy
// of the Bee packages that the simulator names in its simulator.yaml. A copy
// runs with the other packages of the candidate.
//
// The files of the package:
//
//	simulator.go  the description of a simulator, and the traits of a version
//	prepare.go    the steps of a preparation, and their clean up
//	copy.go       the copy of one Bee package, and the imports in it
//	ref.go        from a reference to the Bee code
//	goroot.go     the copy of Go for a deterministic run
package beecode

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"text/template"

	"github.com/gacevicljubisa/beesim/internal/scenario"
)

const (
	beeModule = "github.com/ethersphere/bee/v2"
	// buildDir has everything that a run generates: go.mod, go.sum, the
	// overlay, the generated code and the Go copies. The files of the
	// repository do not change when a scenario names another Bee version.
	buildDir = ".build"
	// generatedDir has the generated code, in the build folder. A file in it
	// has the same path as its place in the repository.
	generatedDir = "src"
	// overlayFile tells the Go tool where the generated code is, in the build
	// folder. See "go help build", flag -overlay.
	overlayFile = "overlay.json"
	// versionsDir is the folder of the copies, in the folder of a simulator.
	versionsDir = "versions"
	// versionTemplate makes the version files, in the folder of a simulator.
	versionTemplate = "version.go.tmpl"
)

// Build is the prepared Bee code of a run.
type Build struct {
	// modFile is <root>/.build/go.mod. Its Bee module is the candidate.
	modFile string
	// overlay is <root>/.build/overlay.json. With it the Go tool sees the
	// generated code in the folder of the simulator.
	overlay string
}

// TestArgs are the arguments that "go test" needs to use the build. The vet
// step of "go test" is off: it cannot enter a folder that is only in the overlay.
func (b *Build) TestArgs() []string {
	return []string{"-modfile=" + b.modFile, "-overlay=" + b.overlay, "-vet=off"}
}

// VersionFile is the value that a version.go.tmpl gets.
type VersionFile struct {
	Name     string            // the name of the version: "candidate", "v284"
	Bee      string            // the tag, the commit or the folder of the code
	Packages map[string]string // entry of bee-packages -> import path
	Traits   map[string]bool   // traits by name
}

// beeCode is the Bee code of one version.
type beeCode struct {
	dir   string // the folder of the code
	label string // a name for the code: the tag, the commit or the folder
}

// Prepare gets the Bee code ready. root is the root folder of the repository.
// other maps a version name to a reference, as bee.other of a scenario. A
// relative folder in a reference is relative to root.
//
//   - The candidate becomes the Bee module of .build/go.mod.
//   - For every version of other, the Bee packages of the simulator are copied
//     to simulators/<simulator>/versions/<name>/.
//   - For the candidate and every version of other, a version file is made from
//     simulators/<simulator>/version.go.tmpl.
//
// These generated files are in .build/src/. The Go tool sees them in the folder
// of the simulator, through the overlay.
func Prepare(root string, sim *Simulator, candidate string, other map[string]string) (*Build, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	names := slices.Sorted(maps.Keys(other))
	for _, name := range names {
		if err := checkRefFrom(root, other[name]); err != nil {
			return nil, fmt.Errorf("version %s: %w", name, err)
		}
	}
	if err := checkRefFrom(root, candidate); err != nil {
		return nil, fmt.Errorf("candidate: %w", err)
	}

	if err := cleanGenerated(root); err != nil {
		return nil, err
	}
	modFile, err := copyModFiles(root)
	if err != nil {
		return nil, err
	}
	code, err := setCandidate(root, modFile, candidate)
	if err != nil {
		return nil, err
	}
	candidatePkgs := make(map[string]string, len(sim.BeePackages))
	for _, pkg := range sim.BeePackages {
		candidatePkgs[pkg] = path.Join(beeModule, pkg)
	}
	candidateFile, err := writeVersionFile(root, sim, scenario.Candidate, code, candidatePkgs)
	if err != nil {
		return nil, fmt.Errorf("candidate: %w", err)
	}
	generated, err := addOtherVersions(root, sim, names, other)
	if err != nil {
		return nil, err
	}
	overlay, err := writeOverlay(root, append(generated, candidateFile))
	if err != nil {
		return nil, err
	}
	// tidy needs the overlay to see the imports of the copies
	if _, err := output(root, "go", "mod", "tidy", "-modfile="+modFile, "-overlay="+overlay); err != nil {
		return nil, err
	}
	return &Build{modFile: modFile, overlay: overlay}, nil
}

// Clean removes what Prepare and DeterministicGo wrote.
func Clean(root string) error {
	return os.RemoveAll(filepath.Join(root, buildDir))
}

// cleanGenerated is Clean without the Go copies, which later runs use again.
func cleanGenerated(root string) error {
	dir := filepath.Join(root, buildDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), goCopyPrefix) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// copyModFiles copies go.mod and go.sum of the repository to the build folder.
// It returns the path of the new go.mod.
func copyModFiles(root string) (string, error) {
	dir := filepath.Join(root, buildDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, file := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, file), b, 0o644); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "go.mod"), nil
}

// setCandidate makes the candidate the Bee module of modFile. It returns the
// code of the candidate.
func setCandidate(root, modFile, ref string) (beeCode, error) {
	if dir, ok := localDirFrom(root, ref); ok {
		if _, err := output(root, "go", "mod", "edit", "-replace", beeModule+"="+dir, modFile); err != nil {
			return beeCode{}, err
		}
		return beeCode{dir: dir, label: localLabel(dir)}, nil
	}
	if _, err := output(root, "go", "get", "-modfile="+modFile, beeModule+"@"+ref); err != nil {
		return beeCode{}, err
	}
	// ref can be a branch, which can move: ask for the version that modFile has
	version, err := output(root, "go", "list", "-modfile="+modFile, "-m", "-f", "{{.Version}}", beeModule)
	if err != nil {
		return beeCode{}, err
	}
	return downloadBee(root, strings.TrimSpace(version))
}

// addOtherVersions writes the package copies and the version file for every
// version in names. It returns their repository-relative paths.
func addOtherVersions(root string, sim *Simulator, names []string, other map[string]string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	module, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	var generated []string
	for _, name := range names {
		files, err := addVersion(root, module, sim, name, other[name])
		if err != nil {
			return nil, fmt.Errorf("version %s: %w", name, err)
		}
		generated = append(generated, files...)
	}
	return generated, nil
}

func addVersion(root, module string, sim *Simulator, name, ref string) ([]string, error) {
	code, err := findBee(root, ref)
	if err != nil {
		return nil, err
	}
	packages := make(map[string]string, len(sim.BeePackages))
	copies := make(map[string]string, len(sim.BeePackages)) // the same, by import path
	for _, pkg := range sim.BeePackages {
		relCopy := path.Join(simulatorsDir, sim.Name, versionsDir, name, path.Base(pkg))
		packages[pkg] = path.Join(module, relCopy)
		copies[path.Join(beeModule, pkg)] = packages[pkg]
	}
	var generated []string
	// a copied file can import every copied package, so copies is complete here
	for _, pkg := range sim.BeePackages {
		copyDir := filepath.Join(simulatorsDir, sim.Name, versionsDir, name, path.Base(pkg))
		files, err := copyPackage(filepath.Join(code.dir, pkg), generatedPath(root, copyDir), path.Join(beeModule, pkg), copies)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			generated = append(generated, filepath.Join(copyDir, file))
		}
	}
	file, err := writeVersionFile(root, sim, name, code, packages)
	if err != nil {
		return nil, err
	}
	return append(generated, file), nil
}

// writeVersionFile writes the version file of the version name. packages maps
// the entries of bee-packages to import paths. It returns the path that the
// file has in the repository, relative to root.
func writeVersionFile(root string, sim *Simulator, name string, code beeCode, packages map[string]string) (string, error) {
	traits, err := readTraits(code.dir, sim.Traits)
	if err != nil {
		return "", err
	}
	templatePath := filepath.Join(simulatorDir(root, sim.Name), versionTemplate)
	b, err := RenderVersionFile(templatePath, VersionFile{Name: name, Bee: code.label, Packages: packages, Traits: traits})
	if err != nil {
		return "", err
	}
	file := filepath.Join(simulatorsDir, sim.Name, "version_"+name+"_gen.go")
	dst := generatedPath(root, file)
	// the candidate has no copy, so the folder can be missing
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		return "", err
	}
	return file, nil
}

// RenderVersionFile returns the version file of one Bee version, made from the
// template of a simulator. The template gets the import path of a Bee package
// with {{importPath "pkg/pushsync"}}. A package that is not in v.Packages and
// a trait that is not in v.Traits are errors.
func RenderVersionFile(templatePath string, v VersionFile) ([]byte, error) {
	importPath := func(pkg string) (string, error) {
		p, ok := v.Packages[pkg]
		if !ok {
			return "", fmt.Errorf("%s is not in bee-packages of %s", pkg, simulatorFile)
		}
		return p, nil
	}
	tmpl, err := template.New(filepath.Base(templatePath)).
		Funcs(template.FuncMap{"importPath": importPath}).
		Option("missingkey=error").
		ParseFiles(templatePath)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// generatedPath is where the generated file or folder with the path rel in the
// repository is on disk.
func generatedPath(root, rel string) string {
	return filepath.Join(root, buildDir, generatedDir, rel)
}

// writeOverlay writes the overlay for the generated files, given as paths
// relative to root. It returns the path of the overlay.
func writeOverlay(root string, generated []string) (string, error) {
	replace := make(map[string]string, len(generated))
	for _, rel := range generated {
		replace[filepath.Join(root, rel)] = generatedPath(root, rel)
	}
	b, err := json.MarshalIndent(map[string]any{"Replace": replace}, "", "  ")
	if err != nil {
		return "", err
	}
	file := filepath.Join(root, buildDir, overlayFile)
	if err := os.WriteFile(file, b, 0o644); err != nil {
		return "", err
	}
	return file, nil
}

// modulePath reads the module path of the repository from its go.mod.
func modulePath(root string) (string, error) {
	out, err := output(root, "go", "mod", "edit", "-json", filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	var mod struct{ Module struct{ Path string } }
	if err := json.Unmarshal([]byte(out), &mod); err != nil {
		return "", fmt.Errorf("module path of %s: %w in %q", root, err, out)
	}
	return mod.Module.Path, nil
}

// output runs a command in the folder dir and returns its standard output. An
// error has the text of both outputs: "go mod download -json" reports a
// failure on standard output, other commands do it on standard error.
func output(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(stderr.String() + stdout.String())
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, text)
	}
	return stdout.String(), nil
}
