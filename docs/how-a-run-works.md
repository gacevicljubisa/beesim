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

`internal/scenario/scenario.go` has the format and the default values, and
`validate.go` the checks. An unknown field or a wrong value ends the run here.

This checks the shared part only. The section of the simulator is kept as it
is; the simulator reads it in step 4. [The scenario file](scenario-file.md) has
every field.

The runner also reads `simulators/<name>/simulator.yaml`, the description of
the simulator (`internal/beecode/simulator.go`).

## 2. Prepare the Bee code

`internal/beecode/prepare.go`, function `Prepare`.

One Go program can hold only one version of a Go module. So:

- The **candidate** is the Bee module of the build. The runner copies `go.mod`
  and `go.sum` into `.build/` and puts the candidate there: a version from the
  network, or a local folder.
- Every **other version** is a copy of Bee packages. `simulator.yaml` names
  them; for pushsync it is `pkg/pushsync`. The copy has no tests, no mock and
  no protobuf messages (`copy.go`).
- For **every version**, the candidate too, the runner writes a file
  `version_<name>_gen.go` from `simulators/pushsync/version.go.tmpl`. That file
  makes a node of the version. A trait of `simulator.yaml` tells the template
  how a version differs (for example one more argument of `New`).

The copies and the version files are under `.build/src/`. The file
`.build/overlay.json` shows them to the Go tool as if they were in the folder
of the simulator. Nothing is written into the source folders, and the `go.mod`
of the repository does not change. Only the exported API of Bee is used, and
the logic of the Bee code is not changed.

## 3. Start the simulator

`cmd/beesim/run.go`. The simulator is a Go test, because virtual time
(`testing/synctest`) works only in a test:

```sh
go test -modfile=.build/go.mod -overlay=.build/overlay.json -vet=off \
  ./simulators/pushsync/ -run ^TestScenario$
```

`-vet=off` is needed: `go vet` cannot enter a folder that exists only in the
overlay.

The runner gives the test the scenario file, the results file and the id of
the run in the variables `BEESIM_SCENARIO`, `BEESIM_RESULTS` and `BEESIM_RUN`
(`internal/runenv/runenv.go`).

## 4. One run for each seed

`simulators/pushsync/scenario_test.go` is the test. It calls `simtest.Run`
(`internal/simtest/run.go`), which reads the scenario and runs it for each
seed:

| Step | Code |
| --- | --- |
| the section `pushsync` of the scenario is read and checked | `simulators/pushsync/section.go` |
| scenario, section and seed become the parameters of a run | `simulators/pushsync/section.go`, `internal/network/params.go` |
| addresses, node groups and peer tables | `internal/network/graph.go` |
| the chunks of the load | `simulators/pushsync/load.go` |
| one pushsync instance for every node, of the Bee version of its group | `simulators/pushsync/nodes.go`, `simulators/pushsync/versions.go` |
| the run: upload, wait, read the counters | `simulators/pushsync/simulation.go` |
| the upload of the origin | `simulators/pushsync/upload.go` |
| the deliveries that the network sees, and the stop rule | `simulators/pushsync/observer.go` |
| the result | `simulators/pushsync/result.go`, `simulators/pushsync/setup.go` |

What a pushsync instance gets in place of the real parts of a Bee node:

| Part of a Bee node | In the simulator | Code |
| --- | --- | --- |
| kademlia | peer selection over a fixed peer table | `internal/network/topology.go` |
| libp2p | streams in memory, with latency and faults | `internal/network/transport.go` |
| accounting, pricer | a credit model, or no limit | `internal/network/credit.go` |
| reserve | a map in memory | `internal/network/store.go` |
| storage radius, warmup | fixed values, or a change at a set time | `internal/network/node.go` |

The upload runs inside a `synctest` bubble. Every wait of a node (a timeout, a
retry delay, the latency of a link) takes network time, not real time.

## 5. The result

`simulators/pushsync/result.go` fills a `result.Result`
(`internal/result/result.go`). It has the setup of the run as named values, the
unit (a chunk) and what the simulator counted. It also has the origin and the
node groups, with the metrics that their pushsync code exports
(`internal/simtest/metrics.go`).
`internal/simtest/run.go` adds the result as one line to the results file. A
line has:

- `format: 2`, the scenario, the simulator, the seed and the id of the run;
- the setup of the run as named values;
- the unit of the work;
- the sets of nodes: the origin and each node group. Each set has its Bee
  version and all the metrics that the Bee code of its nodes exports;
- what the simulator counted, and the time of the run.

beesim also reads the lines from before format 2 (`internal/result/v1.go`). It
does not rewrite them. To keep a results file as a baseline, copy it: a new run
adds lines to the file, and `compare` reads only the last run.

The runner then reads the lines of this run and prints them
(`internal/result/summary.go`).

## 6. Compare

`go run ./cmd/beesim compare <baseline> <new>` reads the last run of two
results files, pairs the lines by seed, and prints the differences
(`cmd/beesim/compare.go`, `internal/result/compare.go`). A scenario file can
stand for its default results file, `results/<name>.jsonl`.

`compare` refuses two runs when:

- they are from different simulators;
- they have no seed in common;
- they differ in a value that must match. For pushsync these are the number of
  full nodes, the radius, the kind of the load and the number of chunks.

Every other difference in the setup is a `note`. Examples are the `model`
settings, the stop rule and the settings of the nodes.

The output has:

- what the simulator counted;
- one table for each role (for pushsync, the origin), per unit of work;
- the Bee metrics of all node groups together, per unit of work;
- the Bee metrics of each node group, per node.

A result from before format 2 has the values that must match, and
`nodes.radius`, `nodes.reachable`, `nodes.public` and `origin.full-node`. It
has no other settings. When only one of the two results has a setting,
`compare` names it in a note. When both results are old, `compare` does not see
a difference in `model` or in the stop rule.

## Add a simulator

A simulator is a folder `simulators/<name>/`. The name starts with a lower case
letter. It has only lower case letters, digits and underscores. The folder
`simulators/pushsync/` has an example of each part.

| File in `simulators/pushsync/` | What it does |
| --- | --- |
| `simulator.yaml` | It has a short text, the Bee packages to copy and the traits. A trait is true when a file of the Bee version contains a given text |
| `version.go.tmpl` | The runner makes one version file from it for each Bee version of a run |
| `versions.go` | It has the code that the version files use. The package must also compile without the version files |
| `section.go` | It reads and checks the section of the scenario file |
| `simulation.go` | It is one run for one seed |
| `setup.go`, `result.go` | They write a `result.Result`: the setup values, the unit, the sets of nodes and the counts |
| `scenario_test.go` | `TestScenario` gives `simtest.Run` a function that builds one run for one seed |
| `section_test.go` | `TestPushsyncScenarioFiles` checks the section of each scenario file. It skips the files of other simulators |

The template gets `.Name`, `.Bee`, `.Packages`, `.Traits.<Name>` and the
function `importPath "<bee package>"`. See `VersionFile` and
`RenderVersionFile` in `internal/beecode/prepare.go`.

Things to watch when adding a simulator:

- `go test ./...` builds `simulators/<name>/` without the overlay, so the
  package must compile with zero generated `version_<name>_gen.go` files.
- Build the graph and the load in the `build` callback of `simtest.Run`
  (outside of the `synctest` bubble). Make the nodes inside `Run` so their
  start time uses virtual time, and close all nodes and background goroutines
  before `Run` returns or the bubble deadlocks.
- `network.NewGraph` always adds an origin as the last node, and
  `network.ParamsFromScenario` leaves its Bee version empty. A simulator
  without an origin must skip that node with `Graph.IsOrigin`.
- `network.Topology` implements only `IsReachable`, `EachConnectedPeer`,
  `EachConnectedPeerRev` and `ClosestPeer` (other `topology.Driver` calls end
  with a nil pointer error), and `network.Store` implements only reserve writes.
- In `result.Result`, `Unit.Count` must be positive. A `NodeSet` with a `Role`
  gets its own table (outside of `ALL NODE GROUPS`) and prints only the values
  of its `Attrs`; a node group (`Role == ""`) uses the names of `Attrs` as
  table columns.
- A copied package of `bee.other` has its own sentinel error variables, so
  `errors.Is` against an error imported from the candidate module will not
  match errors returned by a copy.

## Check that a change keeps the numbers

`go test ./...` skips the simulator, so it does not see that a number of a
result changed. To check a change in the code of beesim:

1. Run a scenario before the change.
2. Make the change.
3. Run the scenario again, into another file.
4. Compare the two files.

```sh
go run ./cmd/beesim run -o results/before.jsonl scenarios/pushsync-small.yaml
# make the change
go run ./cmd/beesim run -o results/after.jsonl scenarios/pushsync-small.yaml
go run ./cmd/beesim compare results/before.jsonl results/after.jsonl
```

Every difference in the tables must be 0. Use a scenario that gives the same
numbers each time. These scenarios do not:

- a scenario with `stall-share` or `stream-reset-share`;
- a scenario in which nodes send the same chunk to each other many times;
- a scenario in which nodes wait for credit: the Bee metric `overdraft_refresh`
  is above 0.

For these scenarios most values differ by a few percent. The upload time and
the small counts can differ by more.
