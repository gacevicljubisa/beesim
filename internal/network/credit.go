package network

import (
	"context"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethersphere/bee/v2/pkg/accounting"
	accountingmock "github.com/ethersphere/bee/v2/pkg/accounting/mock"
	"github.com/ethersphere/bee/v2/pkg/pricer"
	pricermock "github.com/ethersphere/bee/v2/pkg/pricer/mock"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/gacevicljubisa/beesim/internal/scenario"
)

const (
	// refreshRoundTrip is the time from the start of a refresh to its effect,
	// in the discrete credit mode.
	refreshRoundTrip = 60 * time.Millisecond
	// chunkPrice is the base price of a chunk, as in Bee. The pricer multiplies
	// it: a chunk costs more, the farther the peer is from it.
	chunkPrice = 10_000
)

// Credit gives every node its accounting and its pricer. With the mode
// scenario.CreditOff, or no mode, no node refuses a peer. With the other modes
// the nodes share one ledger.
type Credit struct {
	g      *Graph
	ledger *ledger
	free   pricer.Interface
}

// NewCredit returns the credit of the run, as Params.Credit says.
func NewCredit(g *Graph) *Credit {
	c := &Credit{g: g, free: pricermock.NewMockService(10, 10)}
	if p := g.Params.Credit; p.Mode != "" && p.Mode != scenario.CreditOff {
		c.ledger = &ledger{
			threshold: p.Threshold, rate: p.RefreshRate, origin: g.Origin,
			pairs: make(map[[2]int]*balance), refused: make([]atomic.Int64, len(g.Nodes)),
			discrete: p.Mode == scenario.CreditDiscrete, rtt: refreshRoundTrip,
		}
	}
	return c
}

// Accounting returns the accounting of the node.
func (c *Credit) Accounting(node int) accounting.Interface {
	if c.ledger == nil {
		return accountingmock.NewAccounting()
	}
	return &nodeAccounting{l: c.ledger, g: c.g, self: node}
}

// Pricer returns the pricer of the node.
func (c *Credit) Pricer(node int) pricer.Interface {
	if c.ledger == nil {
		return c.free
	}
	return pricer.NewFixedPricer(c.g.Nodes[node].Addr, chunkPrice)
}

// Refused is the number of times that a node did not get credit from a peer.
func (c *Credit) Refused() int64 {
	if c.ledger == nil {
		return 0
	}
	var n int64
	for i := range c.ledger.refused {
		n += c.ledger.refused[i].Load()
	}
	return n
}

// ledger is a model of the accounting between full nodes that pay only with
// pseudosettle (no cheques). Every pair of nodes has one balance. A push that
// would take the debt of the sender over the limit is refused. A push from or
// to the origin has no limit.
//
// The discrete mode follows Bee. The debt does not go down with time, but in
// single refreshes. A push can start one, and it pays at most the refresh rate
// times the whole seconds since the last accepted refresh. The limit is the
// payment threshold. One second of refresh is added to it when the last refresh
// of the sender is at least one second old.
//
// In the continuous mode the debt goes down all the time, at the refresh rate.
// The limit is always the payment threshold plus one second of refresh.
type ledger struct {
	threshold float64
	rate      float64 // per second
	origin    int
	mu        sync.Mutex
	pairs     map[[2]int]*balance
	refused   []atomic.Int64 // per node that wanted to send
	discrete  bool           // at most one refresh per second per pair
	rtt       time.Duration  // duration of one refresh exchange
}

// balance is the balance of the pair (a, b) with a < b: positive when a owes b.
type balance struct {
	owed     float64
	reserved [2]float64 // reserved credit of a and of b
	at       time.Time
	// discrete refresh, per debtor side
	lastRefresh  [2]time.Time
	lastAccepted [2]int64 // unix second of the last accepted refresh
	ongoing      [2]bool
}

// pair returns the balance of nodes a and b, and makes it at the first call.
// The second result is +1 or -1: owed times this sign is what a owes b. In the
// continuous mode pair first applies the refresh since the last call.
func (l *ledger) pair(a, b int) (*balance, float64) {
	k, sign := [2]int{a, b}, 1.0
	if a > b {
		k, sign = [2]int{b, a}, -1.0
	}
	bal := l.pairs[k]
	now := time.Now()
	if bal == nil {
		bal = &balance{at: now}
		l.pairs[k] = bal
	}
	if l.discrete {
		return bal, sign
	}
	// continuous refresh: the debt moves back to zero at the refresh rate
	d := l.rate * now.Sub(bal.at).Seconds()
	switch {
	case bal.owed > d:
		bal.owed -= d
	case bal.owed < -d:
		bal.owed += d
	default:
		bal.owed = 0
	}
	bal.at = now
	return bal, sign
}

// credit reserves price for a push from node from to node to.
func (l *ledger) credit(from, to int, price float64) (accounting.Action, error) {
	if from == l.origin || to == l.origin {
		return noAction{}, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	bal, sign := l.pair(from, to)
	side := 0
	if sign < 0 {
		side = 1
	}
	debt := sign * bal.owed // what from owes to
	limit := l.threshold + l.rate
	if l.discrete {
		now := time.Now()
		// accounting.PrepareCredit: refreshDue is 0 or 1 whole second
		elapsed := 0.0
		if now.Sub(bal.lastRefresh[side]) >= time.Second {
			elapsed = 1
		}
		limit = l.threshold + elapsed*l.rate
		// accounting.settle: refresh when the expected debt reaches the
		// early payment threshold, the debt is at least one second of
		// refresh, the last refresh is older than 999 ms and none runs
		if debt+bal.reserved[side]+price >= l.threshold/2 && debt >= l.rate &&
			now.Sub(bal.lastRefresh[side]) > 999*time.Millisecond && !bal.ongoing[side] {
			bal.ongoing[side] = true
			time.AfterFunc(l.rtt, func() { l.refresh(from, to, side) })
		}
	}
	if debt+bal.reserved[side]+price > limit {
		l.refused[from].Add(1)
		return nil, accounting.ErrOverdraft
	}
	bal.reserved[side] += price
	return &creditAction{l: l, from: from, to: to, price: price, side: side}, nil
}

// refresh completes one refresh exchange: the creditor accepts at most the
// whole seconds since its last accepted refresh times the rate.
func (l *ledger) refresh(from, to, side int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	bal, sign := l.pair(from, to)
	bal.ongoing[side] = false
	now := time.Now()
	sec := now.Unix()
	if sec == bal.lastAccepted[side] {
		return // ErrSettlementTooSoon
	}
	allowance := float64(sec-bal.lastAccepted[side]) * l.rate
	debt := sign * bal.owed
	amount := min(debt, allowance)
	if amount <= 0 {
		return
	}
	bal.owed -= sign * amount
	bal.lastAccepted[side] = sec
	bal.lastRefresh[side] = now
}

type creditAction struct {
	l        *ledger
	from, to int
	price    float64
	side     int
	done     bool
}

func (a *creditAction) Apply() error {
	a.l.mu.Lock()
	defer a.l.mu.Unlock()
	if a.done {
		return nil
	}
	a.done = true
	p, sign := a.l.pair(a.from, a.to)
	p.reserved[a.side] -= a.price
	p.owed += sign * a.price
	return nil
}

func (a *creditAction) Cleanup() {
	a.l.mu.Lock()
	defer a.l.mu.Unlock()
	if a.done {
		return
	}
	a.done = true
	p, _ := a.l.pair(a.from, a.to)
	p.reserved[a.side] -= a.price
}

type noAction struct{}

func (noAction) Apply() error { return nil }
func (noAction) Cleanup()     {}

// nodeAccounting is the view of one node on the ledger. Only PrepareCredit
// has an effect.
type nodeAccounting struct {
	l    *ledger
	g    *Graph
	self int
}

var _ accounting.Interface = (*nodeAccounting)(nil)

func (a *nodeAccounting) PrepareCredit(_ context.Context, peer swarm.Address, price uint64, _ bool) (accounting.Action, error) {
	to, ok := a.g.indexOf(peer)
	if !ok {
		return noAction{}, nil
	}
	return a.l.credit(a.self, to, float64(price))
}

func (a *nodeAccounting) PrepareDebit(context.Context, swarm.Address, uint64) (accounting.Action, error) {
	return noAction{}, nil
}

func (a *nodeAccounting) Balance(swarm.Address) (*big.Int, error) { return big.NewInt(0), nil }

func (a *nodeAccounting) SurplusBalance(swarm.Address) (*big.Int, error) { return big.NewInt(0), nil }
func (a *nodeAccounting) Balances() (map[string]*big.Int, error)         { return nil, nil }
func (a *nodeAccounting) CompensatedBalance(swarm.Address) (*big.Int, error) {
	return big.NewInt(0), nil
}
func (a *nodeAccounting) CompensatedBalances() (map[string]*big.Int, error) { return nil, nil }
func (a *nodeAccounting) PeerAccounting() (map[string]accounting.PeerInfo, error) {
	return nil, nil
}
