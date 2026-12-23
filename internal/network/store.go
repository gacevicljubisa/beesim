package network

import (
	"context"
	"sync"

	"github.com/ethersphere/bee/v2/pkg/storage"
	"github.com/ethersphere/bee/v2/pkg/swarm"
)

// Store is the reserve of a node: a map in memory without a size limit.
type Store struct {
	mu     sync.Mutex
	chunks map[string]swarm.Chunk
	puts   int64
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{chunks: make(map[string]swarm.Chunk)} }

func (s *Store) Report(context.Context, swarm.Chunk, storage.ChunkState) error { return nil }
func (s *Store) ReservePutter() storage.Putter                                 { return s }

func (s *Store) Put(_ context.Context, ch swarm.Chunk) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chunks[ch.Address().ByteString()] = ch
	s.puts++
	return nil
}

// Puts is the number of calls of Put, with the repeated ones.
func (s *Store) Puts() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.puts
}

// Addresses returns the addresses of the chunks in the store, as byte strings.
func (s *Store) Addresses() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.chunks))
	for key := range s.chunks {
		out = append(out, key)
	}
	return out
}
