# The pushsync simulator

It uploads chunks from one origin through a network of full nodes. Every node
runs the pushsync code of its Bee version.

## Scenario files

`go run ./cmd/beesim list` shows every file with its `about` line. The header
of a file has its commands and says how to read its result.

| File in `scenarios/` | Network | Read first |
| --- | --- | --- |
| `pushsync-small.yaml` | the smallest useful network, for a quick try | every value |
| `pushsync-rollout-baseline.yaml`, `pushsync-rollout.yaml` | a network before and after a part of its nodes moves to the candidate | the `compare` of the two files |
| `pushsync-mainnet-mix.yaml`, `pushsync-mainnet-mix-control.yaml` | the Bee versions of mainnet, and the same groups with every node on the candidate | the `compare` of the two files |
| `pushsync-nodes-without-peers.yaml` | 5 % of the nodes cannot forward | `out_of_depth_storing`, `total_failed_send_attempts` |
| `pushsync-network-conditions-small.yaml` | a small network with slow nodes, silent nodes, a warmup and stream resets: a check that these settings work | `not_synced` |

The files of mainnet size have 4,500 nodes at radius 10 and three seeds. To
compare two Bee versions, run a file once for each version with `-candidate` and
`-o`, and compare the two results files.

## What is real and what is a model

| Part | In the simulator |
| --- | --- |
| pushsync of the candidate | the real code of the Bee module |
| pushsync of other versions | the real code of that version, as a copy of `pkg/pushsync` under `.build/src/`; it runs with the other Bee packages of the candidate |
| protobuf messages | the ones of the candidate, for every version |
| peer selection (`ClosestPeer` and the peer iterators of kademlia) | model, `internal/network/topology.go`. Bee v2.8.3 and older get a second rule |
| peer tables | model, `internal/network/graph.go`: built once, in the way kademlia fills its bins; no node joins or leaves |
| which peers a node sees as healthy | model: a fixed share of the peers of a node, `model.healthy-share` |
| credit between nodes | model, `internal/network/credit.go`: the refresh rule of Bee between full nodes, no cheques; or no limit |
| network | model, `internal/network/transport.go`: a fixed latency of 10 to 50 ms for each pair of nodes |
| reserve | model: a map in memory without a size limit |
| stamps | every stamp is taken for valid |
| the pusher | model, `simulators/pushsync/upload.go`: 128 chunks at a time, up to 6 tries after a shallow receipt |

The second rule of peer selection, for Bee v2.8.3 and older: the search stops
at the first bin that is deeper than the proximity of the node to the chunk.
Also, a node that takes itself for not reachable does not count itself as a
candidate. This rule is selected for a version whose `pushsync.New` has the
shallow receipt tolerance argument: the trait `ShallowReceiptTolerance` in
`simulators/pushsync/simulator.yaml`. This is so for the candidate too.

A change in a part that is a model here does not show in a result. For
example, a change in kademlia of the candidate has no effect.

## What the simulator counts

The values of `MEASURED BY THE SIMULATOR`. "Per chunk" is a sum divided by the
number of chunks of the load.

| Value | Meaning |
| --- | --- |
| `not_synced` | chunks that the origin gave up on: 6 shallow receipts, or no peer for 6 minutes. Should be 0 |
| `other_errors` | chunks that ended with another error. Should be 0 |
| `synced_no_copy_in_neighborhood` | chunks that the origin took for synced and that no full node in their neighborhood holds. Should be 0 |
| `stopped_same_chunk_limit` | 1 when the rule `pushsync.stop.same-chunk-same-node` ended the run |
| `not_finished` | chunks that were not done when a stop rule ended the run. When it is not 0, the run is marked as stopped early, and its values per chunk cover only a part of the load |
| `shallow_per_100` | shallow receipts that the origin got, per 100 chunks |
| `upload_seconds` | network time of the upload |
| `origin_calls_over_5s` | calls of the origin for one chunk that took more than 5 s |
| `streams_per_chunk` | streams that all nodes opened |
| `from_origin_per_chunk` | deliveries that the origin sent |
| `forwarded_per_chunk` | deliveries between full nodes |
| `repeated_per_chunk` | deliveries to a node that already had got the chunk from another node |
| `same_chunk_same_node_max` | the highest number of times that one node got one chunk |
| `puts_per_chunk` | writes to a reserve, with the repeated ones |
| `holders_per_chunk` | full nodes that hold the chunk at the end |
| `credit_refused_per_chunk` | times that the credit model refused a push to a peer |

When `stopped_same_chunk_limit` is 1, the result has notes with the ten links
that carried that chunk most often.

## Bee metrics

After the upload the simulator reads every metric that the pushsync code of a
node exports (`bee_pushsync_*`, without that prefix). The result has the values
of the origin, and a sum for each node group. A metric with labels has one
value for each label value, for example `receipt_depth{depth="9"}`. A histogram has two values,
`<name>_sum` and `<name>_count`.

The metrics come from the code of the version of a node. A metric that a
version does not have is 0 for the nodes of that version.

Bee v2.8.3 to v2.8.5 export `total_outgoing_errors` and never count it, so it
is 0 in every result.

Only the metrics of pushsync exist. Kademlia and accounting are models and
export nothing.

## Bee versions that work

Tried on 2026-12-22:

| Role | Version | Result |
| --- | --- | --- |
| candidate | v2.8.3, v2.8.4, v2.8.5, master | works |
| candidate | a local checkout that is built on v2.8.3 | works |
| other version, next to candidate v2.8.5 | v2.8.2, v2.8.3, v2.8.4 | works |
| other version, next to candidate v2.8.5 | v2.8.0, v2.7.0, v2.6.0 | does not compile: the old pushsync uses the tracing API that Bee had before |

## When Bee changes

| Change in Bee | What happens | What to do |
| --- | --- | --- |
| the arguments of `pushsync.New` | compile error | add a trait to `simulators/pushsync/simulator.yaml` and a line for it in `simulators/pushsync/version.go.tmpl`; this covers the candidate and other versions |
| an interface that the simulator implements (`topology.Driver`, `p2p.Streamer`, `accounting.Interface`, `pushsync.Storer`) | compile error | add the method in package `internal/network` |
| the pushsync of an other version does not fit the packages of the candidate | compile error | use a newer other version |
| pushsync calls a method of the topology that the model does not have | the run ends with a nil pointer error | add the method to `internal/network/topology.go` |
| a metric gets another name | the old name is 0 in the result, the new name appears | nothing; `shallow_per_100` reads the metric `shallow_receipt` |
| a change in kademlia or accounting | not visible | change the model in package `internal/network` when the rule matters for pushsync |
| a new version of the pushsync protocol | not visible: nodes are connected by the names of the protocol and the stream only | - |

## Limits

- One origin and one upload in a run.
- No measurements inside the pushsync handler: only what the network sees and
  what the code exports as metrics.
- A node group cannot be put into one neighborhood.
- No CPU limits and no lock contention: a node answers as fast as the latency
  of its links allows.
- When `pushsync.origin.version` names a version of `bee.other`, the upload loop
  does not recognise a shallow receipt of the origin. This is so also for a
  version with the same tag as the candidate. The loop tries such a chunk up to
  20 times, not 6. A chunk that it gives up is counted in `other_errors`, not in
  `not_synced`.
  With `pushsync.origin.outage` there is no limit of 20: the loop tries such a
  chunk until a call succeeds or a stop rule ends the run. A chunk that is not
  done then is counted in `not_finished`.
  `shallow_per_100` is still right: it comes from the metric of the origin.
