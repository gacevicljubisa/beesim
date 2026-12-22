package network

import (
	"slices"
	"testing"

	"github.com/ethersphere/bee/v2/pkg/cac"
)

func TestStore(t *testing.T) {
	ch, err := cac.New([]byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore()

	for range 2 {
		if err := s.Put(t.Context(), ch); err != nil {
			t.Fatal(err)
		}
	}

	if got := s.Puts(); got != 2 {
		t.Errorf("Puts() = %d, want 2", got)
	}
	if got, want := s.Addresses(), []string{ch.Address().ByteString()}; !slices.Equal(got, want) {
		t.Errorf("Addresses() = %x, want %x", got, want)
	}
}
