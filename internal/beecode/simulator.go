package beecode

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	simulatorsDir = "simulators"
	simulatorFile = "simulator.yaml"
)

// Simulator is the description of a simulator: its simulator.yaml.
type Simulator struct {
	// Name is the name of the folder of the simulator. It is the value of
	// "simulator" in a scenario file.
	Name  string `yaml:"-"`
	About string `yaml:"about"`
	// BeePackages are the Bee packages whose code the nodes run. They are
	// copied for every version of bee.other.
	BeePackages []string `yaml:"bee-packages"`
	Traits      []Trait  `yaml:"traits"`
}

// Trait is a fact about the Bee code of one version: true when File of that
// version contains Contains. File is a path in the Bee repository.
type Trait struct {
	Name     string `yaml:"name"`
	About    string `yaml:"about"`
	File     string `yaml:"file"`
	Contains string `yaml:"contains"`
}

// simulatorNames returns the names of the folders under <root>/simulators that
// have a simulator.yaml, sorted.
func simulatorNames(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, simulatorsDir))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		_, err := os.Stat(filepath.Join(simulatorDir(root, entry.Name()), simulatorFile))
		if err == nil {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// LoadSimulator reads <root>/simulators/<name>/simulator.yaml. An unknown
// field is an error. When the folder has no such file, the error lists the
// simulators that exist.
func LoadSimulator(root, name string) (*Simulator, error) {
	file := filepath.Join(simulatorDir(root, name), simulatorFile)
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, unknownSimulator(root, name)
	}
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	sim := Simulator{Name: name}
	// an empty file has nothing to decode: validate says what is missing
	if err := dec.Decode(&sim); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("simulator %s: %w", file, err)
	}
	if err := sim.validate(); err != nil {
		return nil, fmt.Errorf("simulator %s: %w", file, err)
	}
	return &sim, nil
}

func (s *Simulator) validate() error {
	if len(s.BeePackages) == 0 {
		return errors.New("bee-packages: at least one package is required")
	}
	byBase := make(map[string]string, len(s.BeePackages))
	for i, pkg := range s.BeePackages {
		if pkg == "" || strings.HasPrefix(pkg, "/") || strings.HasSuffix(pkg, "/") ||
			path.Clean(pkg) != pkg || pkg == "." || pkg == ".." || strings.HasPrefix(pkg, "../") {
			return fmt.Errorf("bee-packages[%d]: %q is not a package path like pkg/pushsync", i, pkg)
		}
		// the last part of the path is the name of the folder of the copy
		base := path.Base(pkg)
		if first, ok := byBase[base]; ok {
			return fmt.Errorf("bee-packages: %s and %s have the same last part, so their copies would be in one folder", first, pkg)
		}
		byBase[base] = pkg
	}
	seenTraits := make(map[string]bool, len(s.Traits))
	for i, t := range s.Traits {
		if t.Name == "" || t.File == "" || t.Contains == "" {
			return fmt.Errorf("traits[%d]: name, file and contains are required", i)
		}
		if seenTraits[t.Name] {
			return fmt.Errorf("traits[%d]: duplicate trait %q", i, t.Name)
		}
		seenTraits[t.Name] = true
	}
	return nil
}

func simulatorDir(root, name string) string {
	return filepath.Join(root, simulatorsDir, name)
}

func unknownSimulator(root, name string) error {
	names, err := simulatorNames(root)
	if err != nil {
		return fmt.Errorf("no simulator %q: %w", name, err)
	}
	return fmt.Errorf("no simulator %q, the simulators are: %s", name, strings.Join(names, ", "))
}

// readTraits looks for the traits in the Bee code of the folder beeDir. The
// result has every trait, also the ones that are false.
func readTraits(beeDir string, traits []Trait) (map[string]bool, error) {
	values := make(map[string]bool, len(traits))
	for _, t := range traits {
		b, err := os.ReadFile(filepath.Join(beeDir, t.File))
		if err != nil {
			return nil, fmt.Errorf("trait %s: %w", t.Name, err)
		}
		values[t.Name] = bytes.Contains(b, []byte(t.Contains))
	}
	return values, nil
}
