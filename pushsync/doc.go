// Package pushsync is the pushsync simulator: it runs the real pushsync code
// of one or more Bee versions for every node of an artificial network, and
// uploads chunks through it from one origin.
//
// Real code: pushsync of every node (handler, the choice of the next peer
// from the candidates that the topology gives, receipt signature and check,
// the first-hop memory, the metrics).
//
// Model: everything else, from package network. The loop in upload.go stands
// for the pusher of Bee. See docs/pushsync.md.
//
// Where to look:
//
//	versions.go           the view of one pushsync instance, and the Bee versions of a run
//	version_candidate.go  how a node of the candidate is made
//	version.go.tmpl       the same for every other version; the runner writes a file from it
//	config.go             scenario file -> parameters of a run
//	simulation.go         one run, step by step
//	nodes.go              one pushsync instance for every node
//	upload.go             the upload of the origin
//	observer.go           the deliveries that the network sees
//	result.go             what a run measured
//	scenario_test.go      the Go test that the runner starts
package pushsync
