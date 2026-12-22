package network

import (
	"bytes"
	"encoding/binary"

	"github.com/ethersphere/bee/v2/pkg/cac"
	"github.com/ethersphere/bee/v2/pkg/crypto"
	"github.com/ethersphere/bee/v2/pkg/postage"
	"github.com/ethersphere/bee/v2/pkg/soc"
	"github.com/ethersphere/bee/v2/pkg/swarm"
)

// Kinds of load.
const (
	// LoadUpload: content addressed chunks with random addresses.
	LoadUpload = "upload"
	// LoadHotNeighborhood: single owner chunks whose addresses share the
	// first 10 bits (0x51b…, one neighborhood at radius 10), as messages to
	// one listener.
	LoadHotNeighborhood = "hot-neighborhood"
	// LoadNearOrigin: single owner chunks close to the origin but outside of
	// its neighborhood: at proximity radius-1, radius-2 and radius-3 to the
	// origin in turn, moved by ProximityOffset.
	LoadNearOrigin = "near-origin"
)

// Load is the chunks of a run.
type Load struct {
	Kind            string
	Chunks          int
	ProximityOffset int
}

// Chunks returns the chunks of the load. Every chunk has the same stamp; the
// stamp is not valid, a simulator must not check it.
func (g *Graph) Chunks(l Load) []swarm.Chunk {
	seed := g.P.Seed
	stamp := postage.NewStamp(make([]byte, 32), make([]byte, 8), make([]byte, 8), make([]byte, 65))
	content := func(i int) swarm.Chunk {
		data := make([]byte, 16)
		binary.BigEndian.PutUint64(data, uint64(seed))
		binary.BigEndian.PutUint64(data[8:], uint64(i))
		ch, err := cac.New(data)
		if err != nil {
			panic(err)
		}
		return ch
	}
	chunks := make([]swarm.Chunk, l.Chunks)
	if l.Kind != LoadHotNeighborhood && l.Kind != LoadNearOrigin {
		for i := range chunks {
			chunks[i] = content(i).WithStamp(stamp)
		}
		return chunks
	}

	var (
		near   = l.Kind == LoadNearOrigin
		origin = g.Addrs[g.Origin]
		key    = crypto.Secp256k1PrivateKeyFromBytes(bytes.Repeat([]byte{byte(seed) + 7}, 32))
		signer = crypto.NewDefaultSigner(key)
		id     = make([]byte, 32)
		ctr    = uint64(0)
	)
	owner, err := crypto.NewEthereumAddress(key.PublicKey)
	if err != nil {
		panic(err)
	}
	for i := range chunks {
		// try ids until the address of the chunk is where the load wants it
		for {
			ctr++
			binary.BigEndian.PutUint64(id, ctr)
			binary.BigEndian.PutUint64(id[8:], uint64(seed))
			a, err := soc.CreateAddress(id, owner)
			if err != nil {
				panic(err)
			}
			if near {
				if int(swarm.Proximity(a.Bytes(), origin.Bytes())) == int(g.P.Radius)-1-i%3+l.ProximityOffset {
					break
				}
				continue
			}
			if b := a.Bytes(); b[0] == 0x51 && b[1]&0xc0 == 0x80 {
				break
			}
		}
		sch, err := soc.New(append([]byte(nil), id...), content(i)).Sign(signer)
		if err != nil {
			panic(err)
		}
		chunks[i] = sch.WithStamp(stamp)
	}
	return chunks
}
