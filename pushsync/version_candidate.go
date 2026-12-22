package pushsync

import (
	"context"
	"os"
	"runtime/debug"

	"github.com/ethersphere/bee/v2/pkg/log"
	beepushsync "github.com/ethersphere/bee/v2/pkg/pushsync"
	"github.com/ethersphere/bee/v2/pkg/soc"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/gacevicljubisa/beesim/network"
)

// The candidate: its nodes run the pushsync package of the Bee module. When
// the signature of New changes in Bee, this call changes with it.
func init() {
	versions[Candidate] = Version{Bee: candidateBee(), New: func(a NodeArgs) Node {
		ps := beepushsync.New(a.Addr, network.NetworkID, make([]byte, 32), a.Streamer, a.Store, a.Radius, a.Topology, a.FullNode,
			func(swarm.Chunk) {}, func(*soc.SOC) {}, validStamp, log.Noop, a.Accounting, a.Pricer, a.Signer, nil, a.Stabilizer)
		return Node{
			Push: func(ctx context.Context, ch swarm.Chunk) error {
				_, err := ps.PushChunkToClosest(ctx, ch)
				return err
			},
			Handler: ps.Protocol().StreamSpecs[0].Handler,
			Metrics: ps.Metrics,
			Close:   ps.Close,
		}
	}}
}

// candidateBee names the Bee code of the candidate: what the runner says, or
// the version of the Bee module that the program was built with.
func candidateBee() string {
	if label := os.Getenv("BEESIM_CANDIDATE"); label != "" {
		return label
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, d := range info.Deps {
		if d.Path == "github.com/ethersphere/bee/v2" {
			if d.Replace != nil {
				return "local"
			}
			return d.Version
		}
	}
	return "unknown"
}
