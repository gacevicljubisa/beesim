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
//	simulator.yaml    the description for the runner: the Bee packages to copy, and the traits of a version
//	version.go.tmpl   how a node of a Bee version is made; the runner writes a file from it for every version
//	versions.go       the view of one pushsync instance, and the Bee versions of a run
//	section.go        the section "pushsync" of a scenario file, and its checks
//	config.go         scenario and section -> parameters of a run
//	load.go           the chunks of a run
//	simulation.go     one run, step by step
//	nodes.go          one pushsync instance for every node
//	upload.go         the upload of the origin
//	observer.go       the deliveries that the network sees
//	result.go         what a run measured
//	setup.go          the settings of a run, by name, for its result
//	scenario_test.go  the Go test that the runner starts
package pushsync
