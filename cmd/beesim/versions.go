package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/gacevicljubisa/beesim/scenario"
)

const (
	beeModule = "github.com/ethersphere/bee/v2"
	// buildDir has the go.mod and go.sum of a run. The go.mod of the
	// repository does not change when a scenario names another Bee version.
	buildDir = ".build"
	modFile  = buildDir + "/go.mod"
)

// prepare gets the Bee code of a scenario ready for the Go compiler:
//
//   - The candidate becomes the Bee module of .build/go.mod.
//   - For every version of bee.other, the Bee package of the simulator is
//     copied into <simulator>/versions/<name>/, and a version file is written
//     from <simulator>/version.go.tmpl.
//
// One Go program can hold only one version of a module, so the other versions
// are copies of one package. A copy runs with the other packages of the
// candidate.
//
// It returns a name for the code of the candidate, for the results.
func prepare(sc *scenario.Scenario, sim simulator) (string, error) {
	for _, ref := range sc.Bee.Other {
		if err := checkRef(ref); err != nil {
			return "", err
		}
	}
	if err := checkRef(sc.Bee.Candidate); err != nil {
		return "", err
	}
	if err := clean(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return "", err
	}
	for _, f := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(buildDir, f), b, 0o644); err != nil {
			return "", err
		}
	}

	// the candidate
	var label string
	if dir, ok := localDir(sc.Bee.Candidate); ok {
		if _, err := output("go", "mod", "edit", "-replace", beeModule+"="+dir, modFile); err != nil {
			return "", err
		}
		label = localLabel(dir)
	} else {
		if _, err := output("go", "get", "-modfile="+modFile, beeModule+"@"+sc.Bee.Candidate); err != nil {
			return "", err
		}
		version, err := output("go", "list", "-modfile="+modFile, "-m", "-f", "{{.Version}}", beeModule)
		if err != nil {
			return "", err
		}
		label = strings.TrimSpace(version)
	}

	// the other versions
	tmpl, err := template.ParseFiles(filepath.Join(sc.Simulator, "version.go.tmpl"))
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(sc.Bee.Other))
	for name := range sc.Bee.Other {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		ref := sc.Bee.Other[name]
		src, ok := localDir(ref)
		bee := localLabel(src)
		if !ok {
			if src, bee, err = moduleDir(ref); err != nil {
				return "", err
			}
		}
		pkg := filepath.Base(sim.beePackage)
		dst := filepath.Join(sc.Simulator, "versions", name, pkg)
		importPath := selfModule + "/" + sc.Simulator + "/versions/" + name + "/" + pkg
		if err := copyPackage(filepath.Join(src, sim.beePackage), dst, beeModule+"/"+sim.beePackage, importPath); err != nil {
			return "", fmt.Errorf("version %s: %w", name, err)
		}
		tr, err := sim.traits(dst)
		if err != nil {
			return "", err
		}
		var buf bytes.Buffer
		err = tmpl.Execute(&buf, map[string]any{
			"Name": name, "Bee": bee, "Import": importPath,
			"ExtraArgs": tr.ExtraArgs, "OldClosestPeer": tr.OldClosestPeer,
		})
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(sc.Simulator, "version_"+name+"_gen.go"), buf.Bytes(), 0o644); err != nil {
			return "", err
		}
	}
	_, err = output("go", "mod", "tidy", "-modfile="+modFile)
	return label, err
}

// clean removes what prepare wrote.
func clean() error {
	if err := os.RemoveAll(buildDir); err != nil {
		return err
	}
	for name := range simulators {
		if err := os.RemoveAll(filepath.Join(name, "versions")); err != nil {
			return err
		}
		files, _ := filepath.Glob(filepath.Join(name, "version_*_gen.go"))
		for _, f := range files {
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	return nil
}

// copyPackage copies the Go files of a Bee package without its tests, its
// mock and its protobuf messages. The copy uses the messages of the candidate:
// the wire format is the same. Imports of the internal packages of the
// package go to the copy.
func copyPackage(src, dst, oldImport, newImport string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel == "mock" || rel == "pb" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		b = bytes.ReplaceAll(b, []byte(`"`+oldImport+`/internal/`), []byte(`"`+newImport+`/internal/`))
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
}

// checkRef returns an error for a reference that is written as a path and is
// not a folder. Without it the path would go to the Go tool as a version.
func checkRef(ref string) error {
	if _, ok := localDir(ref); !ok && (strings.HasPrefix(ref, ".") || strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "~")) {
		return fmt.Errorf("%s is not a folder", ref)
	}
	return nil
}

// localDir reports whether ref is the folder of a local Bee checkout, and
// returns its absolute path.
func localDir(ref string) (string, bool) {
	if !strings.ContainsAny(ref, "/.~") {
		return "", false
	}
	if rest, ok := strings.CutPrefix(ref, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			ref = filepath.Join(home, rest)
		}
	}
	info, err := os.Stat(ref)
	if err != nil || !info.IsDir() {
		return "", false
	}
	abs, err := filepath.Abs(ref)
	return abs, err == nil
}

// localLabel names the code of a local checkout: the name of its folder and
// what git says about its commit ("-dirty" when it has changes).
func localLabel(dir string) string {
	label := "local:" + filepath.Base(dir)
	if out, err := output("git", "-C", dir, "describe", "--always", "--dirty", "--tags"); err == nil {
		label += "@" + strings.TrimSpace(out)
	}
	return label
}

// moduleDir downloads the Bee module at ref. It returns its folder and its
// version: the tag, or the version that Go makes for a commit.
func moduleDir(ref string) (dir, version string, err error) {
	out, err := output("go", "mod", "download", "-json", beeModule+"@"+ref)
	if err != nil {
		return "", "", err
	}
	var m struct{ Dir, Version string }
	if err := json.Unmarshal([]byte(out), &m); err != nil || m.Dir == "" {
		return "", "", fmt.Errorf("download %s@%s: no folder in %q", beeModule, ref, out)
	}
	return m.Dir, m.Version, nil
}

func output(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return string(out), nil
}
