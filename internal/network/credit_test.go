package network

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ethersphere/bee/v2/pkg/accounting"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

// creditGraph is the pinned network with the credit mode.
func creditGraph(mode scenario.CreditMode) *Graph {
	p := pinParams()
	p.Credit = CreditParams{Mode: mode, Threshold: 25000, RefreshRate: 10000}
	return NewGraph(p)
}

// push asks for the credit of n pushes of the price to the peer, one after
// the other, and applies the ones that pass. It returns which ones passed.
func push(ctx context.Context, t *testing.T, a accounting.Interface, peer swarm.Address, price uint64, n int) []bool {
	t.Helper()
	passed := make([]bool, n)
	for i := range passed {
		action, err := a.PrepareCredit(ctx, peer, price, true)
		if errors.Is(err, accounting.ErrOverdraft) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := action.Apply(); err != nil {
			t.Fatal(err)
		}
		passed[i] = true
	}
	return passed
}

const (
	pass    = true
	refused = false
)

func TestCreditLimit(t *testing.T) {
	type round struct {
		wait time.Duration // before the pushes
		want []bool
	}
	for _, tc := range []struct {
		name   string
		mode   scenario.CreditMode
		rounds []round
	}{
		{"discrete", scenario.CreditDiscrete, []round{
			{0, []bool{pass, pass, pass, refused, refused}},
			{100 * time.Millisecond, []bool{pass, pass, refused, refused}},
			{2 * time.Second, []bool{pass, refused, refused, refused, refused}},
		}},
		{"continuous", scenario.CreditContinuous, []round{
			{0, []bool{pass, pass, pass, refused, refused}},
			// only a part of the debt is gone: one more push fits, a second not.
			// With the discrete rule the whole debt would be gone.
			{time.Second, []bool{pass, refused}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := creditGraph(tc.mode)

			synctest.Test(t, func(t *testing.T) {
				credit := NewCredit(g)
				node := credit.Accounting(0)
				var wantRefused int64
				for i, r := range tc.rounds {
					time.Sleep(r.wait)
					if got := push(t.Context(), t, node, g.Nodes[1].Addr, 10000, len(r.want)); !slices.Equal(got, r.want) {
						t.Errorf("round %d: passed %v, want %v", i, got, r.want)
					}
					for _, passed := range r.want {
						if !passed {
							wantRefused++
						}
					}
					if got := credit.Refused(); got != wantRefused {
						t.Errorf("round %d: Refused() = %d, want %d", i, got, wantRefused)
					}
				}
			})
		})
	}
}

func TestCreditWithoutLimit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mode  scenario.CreditMode
		node  func(g *Graph) int
		price uint64
	}{
		{"credit off", scenario.CreditOff, func(*Graph) int { return 0 }, 1 << 40},
		{"the origin", scenario.CreditDiscrete, func(g *Graph) int { return g.Origin }, 10000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := creditGraph(tc.mode)

			synctest.Test(t, func(t *testing.T) {
				credit := NewCredit(g)
				got := push(t.Context(), t, credit.Accounting(tc.node(g)), g.Nodes[1].Addr, tc.price, 50)
				if slices.Contains(got, refused) {
					t.Errorf("a push was refused: %v", got)
				}
				if got := credit.Refused(); got != 0 {
					t.Errorf("Refused() = %d, want 0", got)
				}
			})
		})
	}
}

// A file writes "off"; the zero value of CreditParams means the same.
func TestNoCreditModes(t *testing.T) {
	for _, mode := range []scenario.CreditMode{"", scenario.CreditOff} {
		if NewCredit(creditGraph(mode)).ledger != nil {
			t.Errorf("credit %q: the nodes have a ledger, want none", mode)
		}
	}
}

func TestUnknownPeerDoesNotChargeNodeZero(t *testing.T) {
	g := creditGraph(scenario.CreditDiscrete)
	credit := NewCredit(g)
	unknown := swarm.MustParseHexAddress("ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff")
	action, err := credit.Accounting(1).PrepareCredit(t.Context(), unknown, 1_000_000, true)
	if err != nil {
		t.Fatalf("PrepareCredit for unknown peer failed: %v", err)
	}
	_ = action.Apply()
	if got := credit.Refused(); got != 0 {
		t.Errorf("Refused() = %d, want 0", got)
	}
}
