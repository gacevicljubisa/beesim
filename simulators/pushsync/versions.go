package pushsync

import (
	"context"
	"fmt"

	"github.com/ethersphere/bee/v2/pkg/accounting"
	"github.com/ethersphere/bee/v2/pkg/crypto"
	"github.com/ethersphere/bee/v2/pkg/p2p"
	"github.com/ethersphere/bee/v2/pkg/pricer"
	"github.com/ethersphere/bee/v2/pkg/stabilization"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/ethersphere/bee/v2/pkg/topology"
	"github.com/gacevicljubisa/beesim/internal/network"
	"github.com/prometheus/client_golang/prometheus"
)

// Node is one pushsync instance. The simulator uses only this view of it, so
// the nodes of one network can run the pushsync packages of different Bee
// versions.
type Node struct {
	Push     func(context.Context, swarm.Chunk) error
	Protocol p2p.ProtocolSpec
	Metrics  func() []prometheus.Collector
	Close    func() error
}

// NodeArgs is what a pushsync instance of any version is made from.
type NodeArgs struct {
	Addr       swarm.Address
	Streamer   p2p.StreamerDisconnecter
	Store      *network.Store
	Radius     func() (uint8, error)
	Topology   topology.Driver
	FullNode   bool
	Accounting accounting.Interface
	Pricer     pricer.Interface
	Signer     crypto.Signer
	Stabilizer stabilization.Subscriber
}

// Version is one Bee version of a run: the candidate, which is the Bee module
// that the simulator is built with, or a copy of the packages of another version.
type Version struct {
	// Bee is the tag, the commit or the folder of the code.
	Bee string
	// OldClosestPeer: the nodes of this version get the peer selection rule
	// of Bee v2.8.3 and older (network.Topology).
	OldClosestPeer bool
	// New makes a node of this version. It uses only the exported API of Bee.
	New func(NodeArgs) Node
}

// versions has the candidate and every other version of the scenario, by name.
// It is empty when the program is not built by the runner.
var versions = map[string]Version{}

// Register adds a Bee version of the run. The version files call it. It
// panics when the name is registered twice.
//
// The runner makes one version file, version_<name>_gen.go, for every version
// of a run from version.go.tmpl.
func Register(name string, v Version) {
	if _, ok := versions[name]; ok {
		panic(fmt.Sprintf("pushsync: the Bee version %q is registered twice", name))
	}
	versions[name] = v
}

// ValidStamp takes every stamp for valid.
func ValidStamp(ch swarm.Chunk) (swarm.Chunk, error) { return ch, nil }
