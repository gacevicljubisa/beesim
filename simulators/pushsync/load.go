package pushsync

import (
	"bytes"
	"encoding/binary"

	"github.com/ethersphere/bee/v2/pkg/cac"
	"github.com/ethersphere/bee/v2/pkg/crypto"
	"github.com/ethersphere/bee/v2/pkg/postage"
	"github.com/ethersphere/bee/v2/pkg/soc"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/gacevicljubisa/beesim/internal/network"
)

// Load is the chunks of a run.
type Load struct {
	Kind   LoadKind `yaml:"kind"`
	Chunks int      `yaml:"chunks"`
	// ProximityOffset moves the proximity of the LoadNearOrigin chunks.
	ProximityOffset int `yaml:"proximity-offset"`
}

// LoadKind says which addresses the chunks have.
type LoadKind string

const (
	// LoadUpload: content addressed chunks with random addresses.
	LoadUpload LoadKind = "upload"
	// LoadHotNeighborhood: single owner chunks whose addresses share the
	// first 10 bits (0x51b…, one neighborhood at radius 10), as messages to
	// one listener.
	LoadHotNeighborhood LoadKind = "hot-neighborhood"
	// LoadNearOrigin: single owner chunks close to the origin but outside of
	// its neighborhood: at proximity radius-1, radius-2 and radius-3 to the
	// origin in turn, moved by ProximityOffset.
	LoadNearOrigin LoadKind = "near-origin"
)

// The addresses of LoadHotNeighborhood: the first byte, and the second byte
// under a mask that keeps its first two bits.
const (
	hotFirstByte      = 0x51
	hotSecondByte     = 0x80
	hotSecondByteMask = 0xc0
)

// ownerKeyOffset gives the key of the owner of the single owner chunks: every
// byte of the key is the last byte of the seed plus this number.
const ownerKeyOffset = 7

// Valid reports whether k is one of the kinds.
func (k LoadKind) Valid() bool {
	switch k {
	case LoadUpload, LoadHotNeighborhood, LoadNearOrigin:
		return true
	}
	return false
}

// nearOriginSteps is the number of proximities that the LoadNearOrigin chunks
// have in turn.
const nearOriginSteps = 3

// proximityOffsets returns the lowest and the highest ProximityOffset for which
// addresses with the proximities of all the LoadNearOrigin chunks exist: from 0
// to swarm.MaxPO. makeChunks does not end with another one.
func (l Load) proximityOffsets(radius uint8) (lowest, highest int) {
	steps := min(l.Chunks, nearOriginSteps)
	return steps - int(radius), int(swarm.MaxPO) + 1 - int(radius)
}

// makeChunks returns the chunks of the load for the graph. Every chunk has
// the same stamp; the stamp is not valid, a simulator must not check it.
func makeChunks(g *network.Graph, l Load) []swarm.Chunk {
	seed := g.Params.Seed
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
		origin = g.Nodes[g.Origin].Addr
		key    = crypto.Secp256k1PrivateKeyFromBytes(bytes.Repeat([]byte{byte(seed) + ownerKeyOffset}, 32))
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
				if int(swarm.Proximity(a.Bytes(), origin.Bytes())) == int(g.Params.Radius)-1-i%nearOriginSteps+l.ProximityOffset {
					break
				}
				continue
			}
			if b := a.Bytes(); b[0] == hotFirstByte && b[1]&hotSecondByteMask == hotSecondByte {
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
