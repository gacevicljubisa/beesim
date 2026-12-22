package pushsync

import (
	"fmt"
	"time"

	"github.com/ethersphere/bee/v2/pkg/crypto"
	"github.com/gacevicljubisa/beesim/network"
)

// buildNodes makes one pushsync instance for every node of the graph, each
// one of the Bee version of its node group, and registers its handler with
// the network. The origin gets no handler: no node sends to it. It must be
// called inside a synctest bubble.
func buildNodes(g *network.Graph, net *network.Net, credit *network.Credit) ([]Node, []*network.Store) {
	var (
		nodes  = make([]Node, len(g.Addrs))
		stores = make([]*network.Store, len(g.Addrs))
		born   = time.Now()
	)
	for i := range g.Addrs {
		version := versions[g.Version[i]]
		topo := g.Topology(i, born)
		topo.OldClosestPeer = version.OldClosestPeer
		stores[i] = network.NewStore()
		nodes[i] = version.New(NodeArgs{
			Addr:       g.Addrs[i],
			Streamer:   net.Streamer(i),
			Store:      stores[i],
			Radius:     g.RadiusFunc(i, born),
			Topology:   topo,
			FullNode:   i != g.Origin || g.P.Origin.FullNode,
			Accounting: credit.Accounting(i),
			Pricer:     credit.Pricer(i),
			Signer:     crypto.NewDefaultSigner(crypto.Secp256k1PrivateKeyFromBytes(g.Keys[i])),
			Stabilizer: g.Stabilization(i, born),
		})
		if i != g.Origin {
			net.Handle(protocolName, i, nodes[i].Handler)
		}
	}
	return nodes, stores
}

// checkVersions reports a Bee version of the run that the program was not
// built with.
func checkVersions(p network.Params) error {
	names := []string{p.Origin.Version}
	for _, grp := range p.Groups {
		names = append(names, grp.Version)
	}
	for _, name := range names {
		if _, ok := versions[name]; !ok {
			return fmt.Errorf("the Bee version %q is not prepared: start the scenario with go run ./cmd/beesim run", name)
		}
	}
	return nil
}
