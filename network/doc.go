// Package network is the artificial network that the simulators share. It
// holds no protocol code of Bee. A simulator makes one real protocol instance
// for every node and gives it these parts in place of the real ones:
//
//   - Graph: the addresses, the node groups and the peer tables (graph.go)
//   - Topology: peer selection over a fixed peer table (topology.go)
//   - Net: streams between the nodes, with latency and faults (transport.go)
//   - Credit: accounting and prices (credit.go)
//   - Store: the reserve of a node (store.go)
//   - Chunks: the load (chunks.go)
//
// Every part is a model. docs/pushsync.md says how each one differs from Bee.
package network
