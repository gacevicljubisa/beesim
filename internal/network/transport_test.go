package network

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ethersphere/bee/v2/pkg/p2p"
)

const (
	testProtocol = "test"
	testStream   = "data"
)

// smallParams is a network of four full nodes and the origin, without faults.
func smallParams() Params {
	return Params{
		Seed: 1, Radius: 1, HealthyShare: 1,
		Groups: []Group{{Name: "a", Count: 4, Version: "candidate", Radius: 1, Reachable: true, Public: true}},
		Origin: Origin{Version: "candidate"},
	}
}

// drain is a handler that reads until the opener closes the stream.
func drain(_ context.Context, _ p2p.Peer, s p2p.Stream) error {
	_, err := io.Copy(io.Discard, s)
	return err
}

// echo is a handler that writes back what it reads.
func echo(_ context.Context, _ p2p.Peer, s p2p.Stream) error {
	_, err := io.Copy(s, s)
	return err
}

// reply is a handler that writes the text and nothing else.
func reply(text string) p2p.HandlerFunc {
	return func(_ context.Context, _ p2p.Peer, s p2p.Stream) error {
		_, err := io.WriteString(s, text)
		return err
	}
}

// newTestNet returns the network of p, where every node has the handler.
func newTestNet(p Params, h p2p.HandlerFunc) *Net {
	g := NewGraph(p)
	net := NewNet(g, Hooks{})
	for i := range g.Nodes {
		net.Handle(i, testSpec(h))
	}
	return net
}

// testSpec is the test protocol with the one stream that the handler answers.
func testSpec(h p2p.HandlerFunc) p2p.ProtocolSpec {
	return p2p.ProtocolSpec{Name: testProtocol, StreamSpecs: []p2p.StreamSpec{{Name: testStream, Handler: h}}}
}

// openNamed opens a stream from one node to another. It closes the stream at
// the end of the test: a stream left open is a deadlock of the bubble.
func openNamed(t *testing.T, net *Net, from, to int, protocol, stream string) (p2p.Stream, error) {
	t.Helper()
	s, err := net.Streamer(from).NewStream(t.Context(), net.g.Nodes[to].Addr, nil, protocol, "", stream)
	if err == nil {
		t.Cleanup(func() { _ = s.Close() })
	}
	return s, err
}

// open opens a stream of the test protocol. It must succeed.
func open(t *testing.T, net *Net, from, to int) p2p.Stream {
	t.Helper()
	s, err := openNamed(t, net, from, to, testProtocol, testStream)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// wantNoStream fails if a stream of the test protocol opens.
func wantNoStream(t *testing.T, net *Net, from, to int) {
	t.Helper()
	if _, err := openNamed(t, net, from, to, testProtocol, testStream); err == nil {
		t.Error("the stream opened, want an error")
	}
}

// wantEcho writes to the stream and fails unless the same text comes back.
func wantEcho(t *testing.T, s p2p.Stream) {
	t.Helper()
	const text = "hello"
	if _, err := io.WriteString(s, text); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(text))
	if _, err := io.ReadFull(s, got); err != nil {
		t.Fatal(err)
	}
	if string(got) != text {
		t.Errorf("got %q back, want %q", got, text)
	}
}

// readAll returns what the other end writes until it closes the stream.
func readAll(t *testing.T, s p2p.Stream) string {
	t.Helper()
	b, err := io.ReadAll(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestStreamCarriesData(t *testing.T) {
	net := newTestNet(pinParams(), echo)

	synctest.Test(t, func(t *testing.T) {
		client := open(t, net, 0, 1)
		start := time.Now()
		wantEcho(t, client)

		lat := net.latency(0, 1)
		if lat < 10*time.Millisecond || lat > 50*time.Millisecond {
			t.Errorf("latency %s is not between 10ms and 50ms", lat)
		}
		if elapsed := time.Since(start); elapsed != 2*lat {
			t.Errorf("round trip took %s, want %s", elapsed, 2*lat)
		}
		if got := net.Streams(); got != 1 {
			t.Errorf("Streams() = %d, want 1", got)
		}
	})
}

func TestStreamFaults(t *testing.T) {
	t.Run("stall", func(t *testing.T) {
		// only the streams to the nodes of group b get no answer
		p := smallParams()
		a, b := p.Groups[0], p.Groups[0]
		b.Name, b.StallShare = "b", 1
		p.Groups = []Group{a, b}
		net := newTestNet(p, echo)
		plain, stalled := firstOfGroup(net.g, 0), firstOfGroup(net.g, 1)

		synctest.Test(t, func(t *testing.T) {
			client := open(t, net, plain, stalled)
			start := time.Now()
			if _, err := client.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
				t.Errorf("Read error = %v, want %v", err, io.EOF)
			}
			if elapsed := time.Since(start); elapsed != time.Minute {
				t.Errorf("Read returned after %s, want 1m", elapsed)
			}

			// the other way round the stream is answered
			wantEcho(t, open(t, net, stalled, plain))
		})
	})

	// these streams end with an error after the latency of the link
	reset, dead := smallParams(), smallParams()
	reset.StreamResetShare = 1
	// the prefix does not change the addresses, so build once to get one
	dead.DeadPrefix = NewGraph(dead).Nodes[1].Addr.String()[:2]
	for _, tc := range []struct {
		name   string
		params Params
		from   int
	}{
		{"reset", reset, 0},
		{"dead node", dead, dead.Nodes()}, // from the origin
	} {
		t.Run(tc.name, func(t *testing.T) {
			net := newTestNet(tc.params, drain)

			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				wantNoStream(t, net, tc.from, 1)
				if elapsed, want := time.Since(start), net.latency(tc.from, 1); elapsed != want {
					t.Errorf("NewStream returned after %s, want %s", elapsed, want)
				}
			})
		})
	}

	t.Run("outage of the origin", func(t *testing.T) {
		p := smallParams()
		p.Origin.OutageFrom, p.Origin.OutageUntil = time.Second, 4*time.Second
		net := newTestNet(p, drain)

		synctest.Test(t, func(t *testing.T) {
			net.Start()
			start := time.Now()

			time.Sleep(2 * time.Second)
			wantNoStream(t, net, net.g.Origin, 1)

			time.Sleep(5*time.Second - time.Since(start))
			open(t, net, net.g.Origin, 1)
		})
	})

	t.Run("stopped run", func(t *testing.T) {
		net := newTestNet(smallParams(), drain)

		synctest.Test(t, func(t *testing.T) {
			net.Stop()
			wantNoStream(t, net, 0, 1)
			if !net.Stopped() {
				t.Error("Stopped() = false, want true")
			}
		})
	})
}

// faultsOfStreams opens n streams from node 0 to node 1, one after the other.
// It returns a letter for each: "r" for a reset, "s" for no answer, "." for a
// stream that is answered.
func faultsOfStreams(t *testing.T, p Params, n int) string {
	t.Helper()
	net := newTestNet(p, reply("answer"))
	var faults strings.Builder
	synctest.Test(t, func(t *testing.T) {
		for range n {
			client, err := openNamed(t, net, 0, 1, testProtocol, testStream)
			switch {
			case err != nil:
				faults.WriteString("r")
			case readAll(t, client) == "":
				faults.WriteString("s")
			default:
				faults.WriteString(".")
			}
		}
	})
	return faults.String()
}

// The draw for a fault depends on the seed, the two nodes and the number of
// the stream. The sequences are pinned: another draw gives other results for
// the same seed.
func TestStreamFaultDraws(t *testing.T) {
	stall, reset := smallParams(), smallParams()
	stall.Groups[0].StallShare = 0.5
	reset.StreamResetShare = 0.5

	for _, tc := range []struct {
		name   string
		params Params
		want   string
	}{
		{"stall", stall, "..s..ssss.....sss..."},
		{"reset", reset, "r.r...rrr.rr...rrr.r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := faultsOfStreams(t, tc.params, 20); got != tc.want {
				t.Errorf("faults of the first 20 streams = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestStreamsReachTheirOwnHandler(t *testing.T) {
	const protocol = "two streams"
	net := NewNet(NewGraph(smallParams()), Hooks{})
	net.Handle(1, p2p.ProtocolSpec{Name: protocol, StreamSpecs: []p2p.StreamSpec{
		{Name: "a", Handler: reply("from a")},
		{Name: "b", Handler: reply("from b")},
	}})

	for _, tc := range []struct{ stream, want string }{
		{"a", "from a"},
		{"b", "from b"},
	} {
		t.Run("stream "+tc.stream, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, err := openNamed(t, net, 0, 1, protocol, tc.stream)
				if err != nil {
					t.Fatal(err)
				}
				if got := readAll(t, client); got != tc.want {
					t.Errorf("the stream answered %q, want %q", got, tc.want)
				}
			})
		})
	}

	for _, tc := range []struct{ name, protocol, stream string }{
		{"unknown stream", protocol, "c"},
		{"unknown protocol", "nobody", "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, err := openNamed(t, net, 0, 1, tc.protocol, tc.stream)
				want := fmt.Sprintf("network: no handler for %s/%s at %s", tc.protocol, tc.stream, net.g.Nodes[1].Addr)
				if err == nil || err.Error() != want {
					t.Errorf("got error %v, want %q", err, want)
				}
			})
		})
	}
}

func TestHandleReplacesProtocol(t *testing.T) {
	const onlyFirst = "only in the first"
	net := NewNet(NewGraph(smallParams()), Hooks{})
	net.Handle(1, p2p.ProtocolSpec{Name: testProtocol, StreamSpecs: []p2p.StreamSpec{
		{Name: testStream, Handler: reply("first")},
		{Name: onlyFirst, Handler: reply("first")},
	}})
	net.Handle(1, testSpec(reply("second")))

	synctest.Test(t, func(t *testing.T) {
		if got := readAll(t, open(t, net, 0, 1)); got != "second" {
			t.Errorf("the stream answered %q, want %q", got, "second")
		}
		if _, err := openNamed(t, net, 0, 1, testProtocol, onlyFirst); err == nil {
			t.Error("a stream of the replaced protocol opened, want an error")
		}
	})
}

func TestFirstMessageHook(t *testing.T) {
	type call struct {
		from, to              int
		protocol, stream, msg string
	}
	var calls []call
	net := NewNet(NewGraph(smallParams()), Hooks{
		FirstMessage: func(from, to int, protocol, stream string, msg []byte) {
			calls = append(calls, call{from, to, protocol, stream, string(msg)})
		},
	})
	net.Handle(3, testSpec(drain))
	// a message has its length in front
	framed := func(msg string) []byte {
		return append(binary.AppendUvarint(nil, uint64(len(msg))), msg...)
	}

	synctest.Test(t, func(t *testing.T) {
		client := open(t, net, 2, 3)
		// the first message arrives in two writes
		first := framed("first")
		for _, part := range [][]byte{first[:3], first[3:], framed("second")} {
			if _, err := client.Write(part); err != nil {
				t.Fatal(err)
			}
		}
	})

	if want := []call{{2, 3, testProtocol, testStream, "first"}}; !slices.Equal(calls, want) {
		t.Errorf("calls of the hook = %v, want %v", calls, want)
	}
}
