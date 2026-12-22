package main

import (
	"bytes"
	"os"
	"path/filepath"
)

// simulator is one simulator of the repository: a folder with a TestScenario
// test and a version.go.tmpl file. The name of the folder is the value of
// "simulator" in a scenario file.
type simulator struct {
	// beePackage is the Bee package whose code the nodes run. For every
	// version of bee.other the runner copies this package.
	beePackage string
	// traits looks at the copy of an older version and returns what the
	// version file of that copy needs.
	traits func(dir string) (traits, error)
}

// traits are the values of version.go.tmpl that depend on the Bee version.
type traits struct {
	// ExtraArgs is added to the arguments of New.
	ExtraArgs string
	// OldClosestPeer: the nodes get the peer selection rule of Bee v2.8.3
	// and older.
	OldClosestPeer bool
}

// simulators is the list of the simulators. To add one, see README.md.
var simulators = map[string]simulator{
	"pushsync": {beePackage: "pkg/pushsync", traits: pushsyncTraits},
}

// pushsyncTraits: Bee v2.8.3 and older take the shallow receipt tolerance as
// the last argument of pushsync.New, and they have the older ClosestPeer of
// kademlia.
func pushsyncTraits(dir string) (traits, error) {
	src, err := os.ReadFile(filepath.Join(dir, "pushsync.go"))
	if err != nil {
		return traits{}, err
	}
	if bytes.Contains(src, []byte("shallowReceiptTolerance uint8,")) {
		return traits{ExtraArgs: ", 1", OldClosestPeer: true}, nil
	}
	return traits{}, nil
}
