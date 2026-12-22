# How a run works

`go run ./cmd/beesim run scenarios/pushsync-rollout.yaml` does these steps.
Each step names the file that has the code.

```mermaid
flowchart TD
    A[scenario file] --> B[runner: read and check the scenario]
    B --> C[runner: prepare the Bee code of every version]
    C --> D[runner: start the simulator, a Go test]
    D --> E[simulator: build the network and the chunks, for one seed]
    E --> F[simulator: one pushsync instance per node]
    F --> G[simulator: upload the chunks from the origin, in virtual time]
    G --> H[simulator: read the counters and the Bee metrics]
    H --> I[results file, one line per seed]
    I --> J[runner: print the tables]
```

## 1. Read and check the scenario

`scenario/scenario.go` is the format, `scenario/validate.go` the checks and
the default values. An unknown field or a wrong value ends the run here.

## 2. Prepare the Bee code

`cmd/beesim/versions.go`, function `prepare`.

One Go program can hold only one version of a Go module. So:

- The **candidate** is the Bee module of the build. The runner copies `go.mod`
  and `go.sum` into `.build/` and puts the candidate there: a version from the
  network, or a local folder.
- Every **other version** is a copy of one Bee package. For the pushsync
  simulator, the runner copies `pkg/pushsync` of that version into
  `pushsync/versions/<name>/pushsync/`, without its tests, its mock and its
  protobuf messages. Then it writes `pushsync/version_<name>_gen.go` from
  `pushsync/version.go.tmpl`. That file makes a node from the copy.

`cmd/beesim/simulators.go` says which Bee package a simulator copies, and how
a copy of an older version differs (for example one more argument of `New`).

## 3. Start the simulator

`cmd/beesim/run.go`. The simulator is a Go test, because virtual time
(`testing/synctest`) works only in a test:

```
go test -modfile=.build/go.mod ./pushsync/ -run ^TestScenario$
```

The runner gives it the scenario file, the results file and the id of the run
in the variables `BEESIM_SCENARIO`, `BEESIM_RESULTS` and `BEESIM_RUN`.

## 4. One run for each seed

`pushsync/scenario_test.go` is the test. For each seed of the scenario:

| Step | Code |
|---|---|
| scenario and seed become the parameters of a run | `pushsync/config.go` |
| addresses, node groups and peer tables | `network/graph.go` |
| the chunks of the load | `network/chunks.go` |
| one pushsync instance for every node, of the Bee version of its group | `pushsync/nodes.go`, `pushsync/versions.go` |
| the run: upload, wait, read the counters | `pushsync/simulation.go` |
| the upload of the origin | `pushsync/upload.go` |
| the deliveries that the network sees, and the stop rule | `pushsync/observer.go` |
| the result | `pushsync/result.go` |

What a pushsync instance gets in place of the real parts of a Bee node:

| Part of a Bee node | In the simulator | Code |
|---|---|---|
| kademlia | peer selection over a fixed peer table | `network/topology.go` |
| libp2p | streams in memory, with latency and faults | `network/transport.go` |
| accounting, pricer | a credit model, or no limit | `network/credit.go` |
| reserve | a map in memory | `network/store.go` |
| storage radius, warmup | fixed values, or a change at a set time | `network/node.go` |

The upload runs inside a `synctest` bubble. Every wait of a node (a timeout, a
retry delay, the latency of a link) takes network time, not real time.

## 5. The result

`pushsync/result.go` fills a `result.Result` (`result/result.go`): what the
simulator counted, and the metrics that the pushsync code of the nodes
exports, for the origin and for each node group. The test adds it as one line
to the results file.

The runner then reads the lines of this run and prints them
(`result/summary.go`).

## 6. Compare

`go run ./cmd/beesim compare <baseline> <new>` reads the last run of two
results files, pairs the lines by seed, and prints the differences
(`result/compare.go`). It refuses two runs that do not have the same number of
nodes, radius, load and number of chunks.
