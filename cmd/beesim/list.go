package main

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// list prints the scenarios of the scenarios folder.
func list() error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	// every path that is printed is relative to the root folder
	rootFS := os.DirFS(root)
	var all []string
	for _, pattern := range []string{"scenarios/*.yaml", "scenarios/*.yml", "scenarios/private/*.yaml", "scenarios/private/*.yml"} {
		matches, _ := fs.Glob(rootFS, pattern)
		all = append(all, matches...)
	}
	slices.Sort(all)
	for _, f := range all {
		sc, err := scenario.LoadFile(filepath.Join(root, f))
		if err != nil {
			problem := strings.ReplaceAll(err.Error(), root+string(filepath.Separator), "")
			fmt.Printf("%s\n    not valid: %s\n", f, problem)
			continue
		}
		fmt.Printf("%s\n    %s\n    simulator %s, %d nodes, radius %d, seeds %v; bee: %s\n",
			f, sc.About, sc.Simulator, sc.Nodes(), sc.Network.Radius, sc.Seeds, strings.Join(beeVersions(sc.Bee), ", "))
	}
	return nil
}

// beeVersions returns the Bee versions of a scenario as "name=reference": the
// candidate, then the others, sorted by name.
func beeVersions(bee scenario.Bee) []string {
	versions := []string{scenario.Candidate + "=" + bee.Candidate}
	for _, name := range slices.Sorted(maps.Keys(bee.Other)) {
		versions = append(versions, name+"="+bee.Other[name])
	}
	return versions
}
