# The scenario file

A scenario file has a shared part and one section. The section has the name of
the simulator, and only that simulator reads it. The [README](../README.md#scenario-file)
has a small example. The files in `scenarios/` have more.

The code is in `internal/scenario/scenario.go` (the shared part) and in
`simulators/pushsync/section.go` and `load.go` (the section).

## Rules

- An unknown field is an error.
- A time has a unit, for example `90s`, `10m` or `200ms`.
- A share is a number from 0 to 1.
- The value 0 gives the default value for `fault.missing-share`,
  `model.credit-threshold`, `model.credit-refresh-rate` and
  `model.healthy-share`.
- A YAML alias in the section cannot point to an anchor outside of the section.
- `list` and `run` check the shared part. The simulator checks its section
  after `run` prepares the Bee code.
- `go test ./...` checks the two parts of every file in `scenarios/`. It does
  not read `scenarios/private/`.
- Before the sections, a pushsync file had `network.origin`, `load` and `stop`
  in the shared part. Such a file gives an error that says what to move.

git ignores `scenarios/private/`. Use this folder for a scenario that is not for
the public repository.

## Shared part

| Field | Meaning | Default |
| --- | --- | --- |
| `simulator` | the name of the folder in `simulators/` | required |
| `about` | one line that says what the scenario is for | empty |
| `seeds` | the scenario runs once for each seed. A seed fixes the addresses, the peer tables and, for pushsync, the chunks | `[1]` |

### `bee`

| Field | Meaning | Default |
| --- | --- | --- |
| `bee.candidate` | the Bee code that the simulator is built with | required |
| `bee.other` | the other Bee versions: a name and the Bee code for each one | none |

- The Bee code is a tag, a commit or a branch of `ethersphere/bee`, or the
  folder of a local checkout.
- A name in `bee.other` starts with a lower case letter. It has only lower case
  letters, digits and underscores. The name `candidate` is not permitted.
- A folder starts with `./`, `../`, `/` or `~/`. In the file it is relative to
  the root folder of the repository.
- The flag `-candidate` replaces `bee.candidate`. A folder after this flag is
  relative to the folder in which you run the command.
- Do not write the path of your own checkout into a file that you commit. Use
  `-candidate`.

### `network`

| Field | Meaning | Default |
| --- | --- | --- |
| `network.radius` | the storage radius, at most 16. The network has `2^radius` neighborhoods | 0 |
| `network.node-groups` | the full nodes, as a list of groups | required |
| `network.radius-transition` | `early` or `late`: the network moves from radius-1 to the radius during the run | no transition |

- The number of nodes is the sum of the counts of the groups. The network needs
  a minimum of one node for each neighborhood.
- The nodes of a group are spread over the whole address space.
- In a transition, each node at the radius of the network changes at its own
  time between 8 s and 28 s. The origin changes at 8 s (`early`) or at 28 s
  (`late`).

### `network.node-groups[]`

| Field | Meaning | Default |
| --- | --- | --- |
| `name` | the name of the group, different for each group | required |
| `count` | the number of nodes | required |
| `version` | `candidate` or a name of `bee.other` | required |
| `reachable` | how the peers of a node see it | `true` |
| `public` | how the node sees itself | the value of `reachable` |
| `radius` | the storage radius of the nodes | `network.radius` |
| `extra-latency` | the time added to every link of a node | 0 |
| `stall-share` | the share of the streams to a node that get no answer | 0 |
| `fault` | a time in which the nodes cannot forward | no fault |
| `fault.kind` | `warmup`, `no-peers` or `missing-peers` | required in `fault` |
| `fault.until` | the end of the fault, in network time | the whole run |
| `fault.missing-share` | for `missing-peers`: the share of its peers that a node does not have | 0.5 |

A node with the fault `warmup` gives an error for every chunk outside of its
neighborhood.

### `model`

| Field | Meaning | Default |
| --- | --- | --- |
| `model.credit` | `off` (no limit), `discrete` (one refresh each second for a pair of nodes, as in Bee) or `continuous` (the debt decreases all the time) | `off` |
| `model.credit-threshold` | the payment threshold | 13,500,000 |
| `model.credit-refresh-rate` | the refresh in one second | 4,500,000 |
| `model.healthy-share` | the share of its peers that a node sees as healthy | 0.32 |
| `model.unhealthy-latency` | the time added to a link when the sender sees the receiver as not healthy | 0 |
| `model.stream-reset-share` | the share of the streams that end with an error | 0 |
| `model.dead-neighborhood-share` | the share of the neighborhoods whose nodes answer no stream | 0 |
| `model.dead-prefix` | the nodes whose address starts with this lower case hex prefix answer no stream | empty |

## Section `pushsync`

### `pushsync.load`

| Field | Meaning | Default |
| --- | --- | --- |
| `pushsync.load.kind` | `upload`, `hot-neighborhood` or `near-origin` | required |
| `pushsync.load.chunks` | the number of chunks | required |
| `pushsync.load.proximity-offset` | for `near-origin`: a number added to the proximity of the chunks to the origin | 0 |

- `upload`: content addressed chunks with random addresses.
- `hot-neighborhood`: single owner chunks whose addresses have the same first 10
  bits. This is one neighborhood at radius 10.
- `near-origin`: single owner chunks near the origin, but outside of its
  neighborhood. Their proximity to the origin is radius-1, radius-2 and radius-3
  in turn, plus the offset. Each proximity must be from 0 to 31, because no
  address has another one. The simulator refuses an offset that gives another
  proximity. A high proximity needs a long search.

### `pushsync.origin`

| Field | Meaning | Default |
| --- | --- | --- |
| `pushsync.origin.version` | the Bee version of the origin: `candidate` or a name of `bee.other` | `candidate` |
| `pushsync.origin.full-node` | `true` makes the origin a full node | `false`, a light node |
| `pushsync.origin.overlay-prefix` | the lower case hex prefix of the address of the origin | empty |
| `pushsync.origin.missing-peers-share` | the share of its peers in the bins below the radius that the origin does not have | 0 |
| `pushsync.origin.outage` | `from` and `until`, in network time: no stream of the origin opens. `until` must be after `from` | no outage |
| `pushsync.origin.radius-change` | `step` (radius-1 for 12 s, then the radius), `down` (the radius for 12 s, then radius-1) or `flap` (a change every 4 s) | no change |

When a file has `network.radius-transition` and `radius-change`, the origin
follows only the transition.

### `pushsync.stop`

| Field | Meaning | Default |
| --- | --- | --- |
| `pushsync.stop.network-time` | no new stream opens after this network time | no limit |
| `pushsync.stop.same-chunk-same-node` | the run stops when one node got one chunk this many times from other full nodes | no limit |

## Make a pair of scenarios

To compare two networks, make two files that differ only in the Bee versions.

1. Copy a scenario file.
2. Change only `bee` and the `version` of the node groups.
3. Keep the order of the groups.
4. If you split a group, put the new group immediately after the old group.

Every node then has the same address and the same peers in the two files. A
difference between the results comes from the Bee version only.
`pushsync-rollout-baseline.yaml` and `pushsync-rollout.yaml` are such a pair.
