# beesim

beesim simulates a network of [Bee](https://github.com/ethersphere/bee) nodes in one process. The nodes run the
real pushsync code of Bee, and the time is virtual. Use beesim to see how a change in Bee behaves in a
network before a release. Run a scenario with one Bee version. Then run it with another version. beesim
compares the numbers of the two runs.

## What you need

You need git and Go (the version in [go.mod](go.mod)). The first run of a Bee version downloads it.

## Quick start

```sh
git clone https://github.com/gacevicljubisa/beesim.git
cd beesim
go run ./cmd/beesim run scenarios/pushsync-small.yaml
```

The run uploads 2,000 chunks through 600 nodes. This is a part of the output:

```text
MEASURED BY THE SIMULATOR       seed 1
not_synced                           0
...
upload_seconds                   1.671
origin_calls_over_5s                 0
streams_per_chunk                9.831
...
```

The origin is the node that uploads. [docs/pushsync.md](docs/pushsync.md) explains every value.

## Commands

Run the commands in this repository. Put the flags before the scenario file.

| Command | Meaning | Example |
| --- | --- | --- |
| `list` | show the scenario files | `go run ./cmd/beesim list` |
| `run` | run a scenario and add the results to a results file | `go run ./cmd/beesim run scenarios/pushsync-small.yaml` |
| `run -candidate` | use other Bee code: a tag, a commit, a branch or a local folder | `go run ./cmd/beesim run -candidate v2.8.4 scenarios/pushsync-small.yaml` |
| `run -o` | write to another results file | `go run ./cmd/beesim run -o results/test.jsonl scenarios/pushsync-small.yaml` |
| `run -deterministic` | get the same numbers from the same code and seed | `go run ./cmd/beesim run -deterministic scenarios/pushsync-small.yaml` |
| `compare` | compare the last runs of two results files, the baseline first | `go run ./cmd/beesim compare results/test.jsonl results/pushsync-small.jsonl` |
| `compare -exact` | check that two deterministic runs are identical | `go run ./cmd/beesim compare -exact results/before.jsonl results/after.jsonl` |
| `clean` | remove `.build/`, the files that a run generates and the copy of Go | `go run ./cmd/beesim clean` |

## Examples

### Test a change in a local Bee checkout

This example uses a checkout in `../bee`. The run includes the changes that you did not commit.

1. Run the release: `go run ./cmd/beesim run -candidate v2.8.5 -o results/release.jsonl scenarios/pushsync-small.yaml`
2. Run your code: `go run ./cmd/beesim run -candidate ../bee -o results/change.jsonl scenarios/pushsync-small.yaml`
3. Compare the results: `go run ./cmd/beesim compare results/release.jsonl results/change.jsonl`

### Compare a network before and after a rollout

The baseline has 100 nodes on v2.8.4 and 1,000 nodes on v2.8.5. In the rollout, 800 of the 1,000 nodes run the candidate.

1. Run the baseline: `go run ./cmd/beesim run -candidate ../bee scenarios/pushsync-rollout-baseline.yaml`
2. Run the rollout: `go run ./cmd/beesim run -candidate ../bee scenarios/pushsync-rollout.yaml`
3. Compare: `go run ./cmd/beesim compare scenarios/pushsync-rollout-baseline.yaml scenarios/pushsync-rollout.yaml`

Use the same `-candidate` for steps 1 and 2. The two runs then use the same shared Bee packages. `compare` reads the default results file of each scenario file.

### Check that a refactoring of Bee changes nothing

1. Run the code before the change: `go run ./cmd/beesim run -deterministic -candidate master -o results/before.jsonl scenarios/pushsync-network-conditions-small.yaml`
2. Run the refactoring: `go run ./cmd/beesim run -deterministic -candidate ../bee -o results/after.jsonl scenarios/pushsync-network-conditions-small.yaml`
3. Compare every value: `go run ./cmd/beesim compare -exact results/before.jsonl results/after.jsonl`

The exit status of step 3 is 0 only when both runs have the same seeds and every value is equal. Else it prints each
difference. [An exact comparison](docs/how-a-run-works.md#7-exact-comparison) has the details and the limits.

### Read a comparison

This example compares two public Bee versions. The scenario gives the same numbers on every run, so you get these numbers too.

1. Run v2.8.4: `go run ./cmd/beesim run -candidate v2.8.4 -o results/v284.jsonl scenarios/pushsync-small.yaml`
2. Run v2.8.5: `go run ./cmd/beesim run -candidate v2.8.5 -o results/v285.jsonl scenarios/pushsync-small.yaml`
3. Compare: `go run ./cmd/beesim compare results/v284.jsonl results/v285.jsonl`

This is a part of the output:

```text
note     the Bee version of the origin is not the same (v2.8.4 and v2.8.5): the values of the origin also show that difference

MEASURED BY THE SIMULATOR       baseline    new    diff  diff %  seeds higher/lower
not_synced                             0      0       0                         0/0
...
streams_per_chunk                  10.15  9.831  -0.316    -3.1                 0/1
from_origin_per_chunk              1.563  1.563       0     0.0                 0/0
...
```

- `baseline`, `new`: the mean of each run, over the seeds that both runs have.
- `diff`, `diff %`: the new value minus the baseline value, and the same in percent of the baseline.
- `seeds higher/lower`: the number of seeds in which the new value is higher, and in which it is lower.

To read the comparison, do these steps:

1. Look for `WARNING` lines. A `WARNING` line names a failure count that is higher than in the baseline, or says that only one of the runs is deterministic.
2. Read the `note` lines. They show what is different in the setup, and which run stopped early.
3. Look for differences that have the same direction in every seed. This scenario has one seed. For a decision, use a scenario with more seeds.

Without `-exact`, `compare` gives no pass or fail. It refuses two runs that are [not comparable](docs/how-a-run-works.md#6-compare).

## Scenario file

To add a scenario, start with a copy of a file in `scenarios/`. This is a complete file:

```yaml
simulator: pushsync
about: 600 nodes, 100 of them on an older version
bee:
  candidate: v2.8.5          # a tag, a commit, a branch or a local folder
  other:
    previous: v2.8.4         # a name for each other version
network:
  radius: 6                  # storage radius: 2^6 = 64 neighborhoods
  node-groups:               # the full nodes
    - {name: upgraded, count: 500, version: candidate}
    - {name: old, count: 100, version: previous}
seeds: [1, 2]                # one run for each seed
pushsync:                    # the section of the simulator
  load: {kind: upload, chunks: 2000}
```

- The section with the name of the simulator has the settings of that simulator. All other fields are shared.
- An unknown field is an error.
- A folder in the file is relative to the root folder of the repository.

[docs/scenario-file.md](docs/scenario-file.md) has every field and its default value.

## Bee versions

The candidate is the Bee module that the simulator is built with. The nodes of another version run
a copy of the `pkg/pushsync` package of that version. This copy uses the other Bee packages
of the candidate, so the two versions must be close.
[docs/pushsync.md](docs/pushsync.md#bee-versions-that-work) lists the versions that work.

## Results

A run adds one line for each seed to `results/<scenario>.jsonl`. git ignores this folder. beesim also reads
the results files of its older versions.

With `run -deterministic`, the same code and the same seed give the same numbers. Only `wall_seconds` and the time of
the run differ. In a normal run the numbers can change from run to run when nodes wait for credit (the Bee metric
`overdraft_refresh` is above 0), and when nodes send the same chunk to each other many times.
[Why the numbers change](docs/how-a-run-works.md#when-the-numbers-change) explains this. Compare two runs of the same mode.

## Where is what

| Path | Content |
| --- | --- |
| `cmd/beesim/` | the commands |
| `internal/scenario/` | the scenario file: format, default values and checks |
| `internal/beecode/` | the Bee code of a run |
| `internal/network/` | the model network: addresses, peers, streams, credit and storage |
| `internal/result/` | the results file, the tables and `compare` |
| `internal/simtest/`, `internal/runenv/`, `internal/testutil/` | the shared code of the simulator tests and the unit tests |
| `simulators/pushsync/` | the pushsync simulator |
| `scenarios/` | [the scenario files](docs/pushsync.md#scenario-files); git ignores `scenarios/private/` |
| `docs/` | [how a run works](docs/how-a-run-works.md), [the pushsync simulator](docs/pushsync.md), [the scenario file](docs/scenario-file.md) |

## Add a simulator

Use `simulators/pushsync/` as the example. `cmd/`, `internal/scenario` and `internal/result` do not change.

1. Make the folder `simulators/<name>/`.
2. Write `simulator.yaml`: the Bee packages to copy.
3. Write `version.go.tmpl`: the template that makes a node of one Bee version.
4. Write the simulation, its section of the scenario file and its result.
5. Write a `TestScenario` test that calls `simtest.Run`.
6. Add a scenario file.
7. Write a test that checks the scenario file.
8. Run `go test ./...`.

[How a run works](docs/how-a-run-works.md#add-a-simulator) gives the details of each step.

## Limits

- Only the pushsync code is real. Peer selection, credit, network, storage and stamps are models.
  A change in those parts of Bee does not show in a result.
- A run has one origin and one upload. It has no pull sync, no retrieval and no CPU limits.
- A result has the sums at the end of a run, not the values over time.
- A deterministic run checks one order of events, not all the orders that can happen.
