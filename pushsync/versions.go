package pushsync

import (
	"context"

	"github.com/ethersphere/bee/v2/pkg/accounting"
	"github.com/ethersphere/bee/v2/pkg/crypto"
	"github.com/ethersphere/bee/v2/pkg/p2p"
	"github.com/ethersphere/bee/v2/pkg/pricer"
	"github.com/ethersphere/bee/v2/pkg/stabilization"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/ethersphere/bee/v2/pkg/topology"
	"github.com/gacevicljubisa/beesim/network"
	"github.com/gacevicljubisa/beesim/scenario"
	"github.com/prometheus/client_golang/prometheus"
)

// Candidate is the name of the Bee version that the simulator is built with:
// the Bee module of go.mod. Every other version of a scenario is a copy of
// the pushsync package of that version, see version.go.tmpl.
const Candidate = scenario.Candidate

// protocolName is the name that pushsync gives to a new stream.
const protocolName = "pushsync"

// Node is one pushsync instance. The simulator uses only this view of it, so
// the nodes of one network can run the pushsync packages of different Bee
// versions.
type Node struct {
	Push    func(context.Context, swarm.Chunk) error
	Handler p2p.HandlerFunc
	Metrics func() []prometheus.Collector
	Close   func() error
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

// Version is one Bee version of a run.
type Version struct {
	// Bee is the tag, the commit or the folder of the code.
	Bee string
	// OldClosestPeer: the nodes of this version get the peer selection rule
	// of Bee v2.8.3 and older (network.Topology).
	OldClosestPeer bool
	// New makes a node of this version. It uses only the exported API of Bee.
	New func(NodeArgs) Node
}

// versions has the candidate and every other version of the scenario. The
// version files fill it when the program starts: version_candidate.go, and
// one version_<name>_gen.go for each other version.
var versions = map[string]Version{}

// validStamp takes every stamp for valid.
func validStamp(ch swarm.Chunk) (swarm.Chunk, error) { return ch, nil }
