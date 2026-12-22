# beesim

Network simulators for [Bee](https://github.com/ethersphere/bee).

A simulator runs the real protocol code of Bee for many nodes in one process.
The nodes are connected by an artificial network, and time is virtual, so
minutes of network time take seconds. The nodes of one network can run
different Bee versions. A scenario file says which versions, how many nodes of
each, and what load.

There is one simulator now: `pushsync`.

Use it to see how a change in Bee behaves in a network before a release: run a
scenario with the release, run it with the change, and compare the numbers.

## Commands

Run them in the root folder of this repository. You need Go (the version in
`go.mod`) and git. The first run of a Bee version downloads it.

```sh
# the scenarios of the scenarios folder
go run ./cmd/beesim list

# run a scenario; it prints the results and adds them to results/<scenario>.jsonl
go run ./cmd/beesim run scenarios/pushsync-small.yaml

# the same scenario with other Bee code as the candidate: a tag, a commit, a branch ...
go run ./cmd/beesim run -candidate v2.8.4 scenarios/pushsync-small.yaml
go run ./cmd/beesim run -candidate master scenarios/pushsync-small.yaml

# ... or the folder of a local checkout of Bee (here ../bee), with the changes that are not committed
go run ./cmd/beesim run -candidate ../bee scenarios/pushsync-small.yaml

# write the results to another file
go run ./cmd/beesim run -o results/small-v284.jsonl -candidate v2.8.4 scenarios/pushsync-small.yaml

# compare the last runs of two results files: baseline first, then the new run
go run ./cmd/beesim compare results/small-v284.jsonl results/pushsync-small.jsonl

# remove the files that a run wrote into the source folders
go run ./cmd/beesim clean

# the unit tests of this repository (the simulator itself is skipped)
go test ./...
```

Time of a run on a laptop: about 5 s for 600 nodes, about 1 minute for 4,500
nodes with two versions and two seeds.

## Common tasks

### Test a change in the Bee repository

Run a scenario with the last release and with your checkout, into two files,
and compare them:

```sh
go run ./cmd/beesim run -candidate v2.8.5  -o results/small-release.jsonl scenarios/pushsync-small.yaml
go run ./cmd/beesim run -candidate ../bee  -o results/small-change.jsonl  scenarios/pushsync-small.yaml
go run ./cmd/beesim compare results/small-release.jsonl results/small-change.jsonl
```

### Compare a network before and after a rollout

`pushsync-rollout-baseline.yaml` is a network with 100 nodes on v2.8.4 and
1,000 nodes on v2.8.5. `pushsync-rollout.yaml` is the same network with 800 of
the 1,000 nodes on the candidate.

```sh
go run ./cmd/beesim run -candidate ../bee scenarios/pushsync-rollout-baseline.yaml
go run ./cmd/beesim run -candidate ../bee scenarios/pushsync-rollout.yaml
go run ./cmd/beesim compare results/pushsync-rollout-baseline.jsonl results/pushsync-rollout.jsonl
```

No node of the baseline runs the candidate. The baseline gets the same
`-candidate` because the copies of v2.8.4 and v2.8.5 run with the other Bee
packages of the candidate: the two runs are then built from the same code.

Two runs can be compared when they have the same number of nodes, radius,
load and number of chunks, and at least one seed in common. `compare` refuses
when they do not. It cannot see a difference in the `model` and `stop`
settings or in the other fields of a node group: a result does not have them.
To make
your own pair of scenarios, copy a file and change only `bee` and the versions
of the node groups. Keep the order of the groups, and put a group that you
split right after the group it comes from: every node then keeps its address
and its peers, and a difference comes from the Bee version only.

### Read a comparison

```
MEASURED BY THE SIMULATOR   baseline    new    diff  diff %  seeds higher/lower
streams_per_chunk              10.15  9.831  -0.316    -3.1                 0/3
```

- `baseline` and `new` are the means over the seeds that both runs have.
- `seeds higher/lower` counts the seeds in which the new run is higher and
  lower than the baseline. Seeds differ a lot from each other: a difference
  that goes the same way in every seed is worth a look, a difference in the
  mean alone is not.
- The tables: what the simulator counted, the Bee metrics of the origin, the
  Bee metrics of all full nodes (per chunk), and the Bee metrics of every
  node group (per node).
- A `WARNING` line names a count of failures that is higher than in the
  baseline. There are no thresholds and no pass or fail.

[docs/pushsync.md](docs/pushsync.md) explains every value.

## Where is what

| Path | Content |
|---|---|
| `scenarios/` | the scenario files; the only place where versions, node groups, load and model settings are combined |
| `scenario/` | the format of a scenario file (`scenario.go`) and its checks (`validate.go`) |
| `cmd/beesim/` | the commands. `run.go`: the steps of a run. `versions.go`: how the Bee code of a scenario is prepared |
| `network/` | the artificial network that all simulators share: addresses and peer tables, peer selection, streams, credit, storage, chunks. One file for each part |
| `pushsync/` | the pushsync simulator. `simulation.go` is one run, step by step |
| `result/` | the form of a result, the results file, and the tables of `run` and `compare` |
| `docs/` | [how a run works](docs/how-a-run-works.md), and [what is real and what is a model in the pushsync simulator](docs/pushsync.md) |
| `results/` | one `.jsonl` file per scenario, one line per run and seed. Not in git |
| `.build/`, `pushsync/versions/`, `pushsync/version_*_gen.go` | written by a run. Not in git |

## Scenario file

```yaml
simulator: pushsync
about: One line that says what the scenario is for

bee:
  candidate: v2.8.5          # tag, commit or branch of ethersphere/bee, or the folder of a local checkout
  other:                     # any number of other versions, each with a name
    previous: v2.8.4

network:
  radius: 10                 # storage radius: 1,024 neighborhoods
  origin:
    version: candidate       # the node that uploads; default "candidate"
  node-groups:               # the full nodes
    - {name: upgraded, count: 3700, version: candidate}
    - {name: old, count: 650, version: previous}
    - {name: old-unreachable, count: 150, version: previous, reachable: false}

load: {kind: upload, chunks: 26496}
model: {credit: discrete}
stop: {network-time: 90s, same-chunk-same-node: 20000}
seeds: [1, 2]
```

- The number of nodes is the sum of the group counts. A network needs at least
  one node per neighborhood: `2^radius` nodes.
- The nodes of a group are spread over the whole address space, in an order
  that depends only on the seed.
- The scenario runs once for each seed. A seed fixes the addresses, the peer
  tables and the chunks.
- An unknown field in the file is an error.
- `-candidate` on the command line replaces `bee.candidate`. Do not write the
  path of your own checkout into a scenario file that you commit.

Optional fields, all off by default:

| Field | Effect |
|---|---|
| `node-groups[].reachable` | how the peers of a node see it; default true |
| `node-groups[].public` | how the node sees itself; default the same as `reachable` |
| `node-groups[].radius` | storage radius of the nodes; default the radius of the network |
| `node-groups[].extra-latency` | time added to every link of the nodes |
| `node-groups[].stall-share` | share of the streams to the nodes that get no answer |
| `node-groups[].fault` | `kind: warmup`, `no-peers` or `missing-peers`, with `until` and `missing-share` |
| `network.radius-transition` | the network moves from radius-1 to the radius during the upload; `early` or `late` says when the origin changes |
| `network.origin.full-node` | the origin is a full node; default a light node |
| `network.origin.overlay-prefix` | hex prefix of the address of the origin |
| `network.origin.missing-peers-share` | the origin does not have this share of its peers below the radius |
| `network.origin.outage` | `from` and `until`: no stream of the origin opens |
| `network.origin.radius-change` | `step`, `down` or `flap` |
| `load.kind` | `upload`, `hot-neighborhood` (single owner chunks into one neighborhood) or `near-origin` (single owner chunks close to the origin, with `load.proximity-offset`) |
| `model.credit` | `off`, `discrete` (as in Bee) or `continuous`; with `model.credit-threshold` and `model.credit-refresh-rate` |
| `model.healthy-share` | share of its peers that a node sees as healthy; default 0.32 |
| `model.unhealthy-latency` | time added to a link when the sender sees the receiver as not healthy |
| `model.stream-reset-share` | share of the streams that end with an error |
| `model.dead-neighborhood-share`, `model.dead-prefix` | neighborhoods or nodes that answer no stream |
| `stop.network-time` | no new stream opens after this network time |
| `stop.same-chunk-same-node` | the run stops when one node got one chunk this many times |

A file in `scenarios/private/` is not in git. Use that folder for a scenario
that is not for the public repository.

## Bee versions

- `bee.candidate` is the Bee module that the simulator is built with. The
  `go.mod` of the repository does not change: a run uses its own copy in
  `.build/`.
- For each entry of `bee.other`, the runner copies the simulated package
  (`pkg/pushsync`) of that version into `pushsync/versions/<name>/` and writes
  a small file that makes nodes from it. Nodes of that version run the copy,
  together with the other Bee packages of the candidate.
- Only the exported API of Bee is used. Bee code is not changed.

Because a copy runs with the other packages of the candidate, another version
must be close to the candidate. Next to v2.8.5 as the candidate, v2.8.2,
v2.8.3 and v2.8.4 work, and v2.8.0 and older do not compile. As the candidate,
v2.8.4 and newer work. [docs/pushsync.md](docs/pushsync.md) says what to do
when a new Bee version changes the API.

## Results

Each run adds one JSON line per seed to `results/<scenario>.jsonl`: the
scenario, the seed, the node groups with their Bee versions, what the
simulator counted, and all the metrics that the Bee code of the nodes exports,
for the origin and for each node group. `compare` uses the last run of a file.
Copy a results file to keep it as a baseline.

A run with the same seed and the same code repeats to the last digit. The
exceptions are scenarios with streams without an answer or with stream resets,
and runs in which nodes send the same chunk to each other many times. Two runs
of those differ: most values by a few percent, the upload time by more.

## Add a scenario

Copy a file in `scenarios/`, change it, and run it. `scenario/scenario.go` has
every field with a comment.

## Add a simulator

A simulator is a folder like `pushsync/`:

1. A `TestScenario` test. It reads the scenario file named in
   `BEESIM_SCENARIO`, runs it for each seed, and adds its results to the file
   named in `BEESIM_RESULTS`.
2. A `version.go.tmpl` file, from which the runner writes one file for each
   other Bee version.
3. One entry in `simulators` in `cmd/beesim/simulators.go`: the Bee package to
   copy for other versions.

The network of package `network` and the result of package `result` are made
for more than one simulator. A scenario file names its simulator in the
`simulator` field.

## Limits

- Only pushsync is real code. Peer selection, credit, network, storage and
  stamps are models. A change in those parts of Bee does not show in a result.
- One origin, one upload. No pull sync, no retrieval, no CPU limits.
- A node group cannot be put into one neighborhood.
- Results are sums at the end of a run, not values over time.
