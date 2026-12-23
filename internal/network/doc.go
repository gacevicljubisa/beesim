// Package network is the artificial network that the simulators share. It
// holds no protocol code of Bee. A simulator makes one real protocol instance
// for every node and gives it these parts in place of the real ones:
//
//   - Graph: the addresses, the node groups and the peer tables (graph.go)
//   - the radius and the warmup of a node (node.go)
//   - Topology: peer selection over a fixed peer table (topology.go)
//   - Net: streams between the nodes, with latency and faults (transport.go)
//   - Credit: accounting and prices (credit.go)
//   - Store: the reserve of a node (store.go)
//
// Params says what the network of a run looks like, and ParamsFromScenario
// makes it from the shared part of a scenario (params.go). random.go has the hash
// behind the random choices of the model, and says what each one depends on.
//
// NewGraph always adds an origin as the last node, and ParamsFromScenario
// leaves its Bee version empty. A simulator without an origin must skip that
// node with Graph.IsOrigin, or it looks for a Bee version with the name "".
//
// Every part is a model. docs/pushsync.md says how each one differs from Bee.
package network
