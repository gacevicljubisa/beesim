package pushsync

import (
	"context"
	"errors"
	"sync"
	"time"

	beepushsync "github.com/ethersphere/bee/v2/pkg/pushsync"
	"github.com/ethersphere/bee/v2/pkg/swarm"
	"github.com/ethersphere/bee/v2/pkg/topology"
)

// Constants of the pusher of Bee.
const (
	concurrentPushes = 128
	retryCount       = 6
)

const (
	// startStep is the time between the starts of two workers.
	startStep = time.Microsecond
	// notFoundWaits is how many times the origin waits 5 s for a peer before
	// it gives a chunk up: 6 minutes, more than the 5 minutes for which
	// pushsync skips a peer that failed for the chunk. The pusher of Bee has
	// no limit; a run of the simulator must end.
	notFoundWaits = 72
	// otherErrorLimit is how many other errors a chunk can get.
	otherErrorLimit = 20
)

// outcome is what happened to one chunk of the upload.
type outcome struct {
	selfStored  bool // a full-node origin got ErrWantSelf: it stores the chunk itself
	notSynced   bool // the origin gave the chunk up
	notFinished bool // a stop rule ended the run before the chunk was done
	otherError  string
}

// outcomes has the outcome of every chunk and counts the long calls of the
// origin.
type outcomes struct {
	mu          sync.Mutex
	chunks      map[string]outcome
	callsOver5s int
}

func (o *outcomes) call(d time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if d > 5*time.Second {
		o.callsOver5s++
	}
}

func (o *outcomes) set(addr swarm.Address, out outcome) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.chunks[addr.ByteString()] = out
}

// upload stands for the pusher of Bee: concurrentPushes chunks at a time, and
// for each chunk up to retryCount calls that end with a shallow receipt. With
// keepTrying, for an origin with an outage, the waits for a peer and the other
// errors have no limit; the shallow receipts still have theirs. The upload ends
// when stopped reports true.
func upload(origin Node, chunks []swarm.Chunk, keepTrying bool, stopped func() bool) *outcomes {
	var (
		out  = &outcomes{chunks: make(map[string]outcome)}
		wg   sync.WaitGroup
		work = make(chan swarm.Chunk)
	)
	for k := range concurrentPushes {
		wg.Go(func() {
			// Two pushes that start at the same instant and take the same
			// route end at the same instant, and the scheduler then decides
			// which result the first-hop memory gets last. No two workers
			// start at the same instant.
			time.Sleep(time.Duration(k) * startStep)
			for ch := range work {
				out.set(ch.Address(), pushChunk(origin, ch, out, keepTrying, stopped))
			}
		})
	}
	for _, ch := range chunks {
		work <- ch
	}
	close(work)
	wg.Wait()
	return out
}

// pushChunk calls the origin for one chunk until the chunk is synced or given up.
func pushChunk(origin Node, ch swarm.Chunk, out *outcomes, keepTrying bool, stopped func() bool) outcome {
	var shallow, others, waits int
	for {
		if stopped() {
			return outcome{notFinished: true}
		}
		start := time.Now()
		err := origin.Push(context.Background(), ch)
		out.call(time.Since(start))
		switch {
		case err == nil:
			return outcome{}
		case errors.Is(err, topology.ErrWantSelf):
			return outcome{selfStored: true}
		case errors.Is(err, beepushsync.ErrShallowReceipt), errors.Is(err, beepushsync.ErrOutOfDepthStoring):
			if shallow++; shallow >= retryCount {
				return outcome{notSynced: true}
			}
		case errors.Is(err, topology.ErrNotFound):
			if waits++; waits > notFoundWaits && !keepTrying {
				return outcome{notSynced: true}
			}
			time.Sleep(5 * time.Second)
		default:
			// the pusher repeats without a limit; the simulator stops
			if others++; others >= otherErrorLimit && !keepTrying {
				return outcome{otherError: err.Error()}
			}
		}
	}
}
