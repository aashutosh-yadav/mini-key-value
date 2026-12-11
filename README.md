# mini-key-value

A small distributed key-value store written in Go. It runs as a cluster of three nodes that replicate every write with [Raft](https://raft.github.io/raft.pdf), elect a new leader if the current one dies, and recover their data after a restart.

I built it to understand how Raft is used in real systems. The code is deliberately plain Go, with no clever tricks, so every line can be explained.

## Features

- Set, get and delete keys over a simple HTTP API
- Writes replicated across three nodes with [hashicorp/raft](https://github.com/hashicorp/raft); a write succeeds once a majority (2 of 3) has it
- Automatic leader election, so the cluster keeps working when a node is killed
- Raft log and snapshots saved to disk, so a restarted node recovers its data
- Log compaction with snapshots, so the log does not grow forever
- A client that finds the current leader and retries when it changes
- One-command cluster with Docker Compose
- Tests for the store, the HTTP handlers, the state machine, a real three-node cluster, leader failure and snapshots

## How it works

```
client / curl --HTTP--> server --raft.Apply(bytes)--> Raft log --replicated--> followers
                          |                               |
                          |                    committed (a majority has it)
                          |                               |
                          |                       FSM.Apply on EVERY node
                          |                               |
                          +---- reads (leader) ------> store (map + mutex)
```

- **Store** (`store/`): a Go map protected by a mutex. Every write is described as a `Command{Op, Key, Value}`, which is plain data that can be replicated.
- **Server** (`server/`): the HTTP handlers. A write is turned into JSON and handed to `raft.Apply`. A read goes straight to the store, but only on the leader unless you ask for `?stale=true`.
- **Raft** (`raft/`): the FSM that wraps the store (`Apply`, `Snapshot`, `Restore`), and the setup of a Raft node (BoltDB for the log, files for snapshots, TCP between nodes).
- **Cluster** (`docker-compose.yml`): node1 creates a cluster of one. node2 and node3 join through `POST /join`, and the leader adds them with `AddVoter`.
- **Client** (`client/`): asks every node for `/status`, picks the leader, and retries if the leader changes.

The key idea: **a cluster does not copy the store, it copies the commands, and every node applies them in the same order.**

Raft decides the order and when a command is committed. The store never knows Raft exists, and the FSM is the small adapter between the two.

## Project structure

```
mini-key-value/
  go.mod  go.sum
  main.go                 starts a node
  Dockerfile  .dockerignore  .gitignore
  docker-compose.yml      the 3-node cluster
  README.md
  blog.md                 build notes, written as I went
  store/
    store.go              map + mutex (Set, Get, Delete)
    command.go            Command type and Apply
    snapshot.go           GetAll and ReplaceAll, used by the FSM
  raft/
    fsm.go                the state machine Raft drives
    raft.go               sets up one Raft node
  server/
    server.go             HTTP handlers
  client/
    main.go               CLI that finds the leader
  tests/                  all tests, in their own package
  scripts/
    failure-test.sh       kills the leader, then two nodes
    snapshot-test.sh      snapshots, compaction, restart, catch-up
```

The tests live in their own `tests/` folder. Go can only import a non-`main` package from another folder, which is why the code is split into `store/`, `raft/` and `server/`.

## Requirements

- Go (the version in `go.mod`)
- Docker with Compose v2 (`docker compose`) for the cluster

```bash
go mod tidy      # downloads hashicorp/raft and raft-boltdb
```

## Run a single node

A new cluster needs one node to create it. Pass `-bootstrap` the first time:

```bash
go run . -bootstrap
```

The node serves HTTP on port 8080, uses `127.0.0.1:7000` for Raft, and keeps its Raft data in `data/node1`. After about two seconds it elects itself leader. If you restart it, it recovers its data from `data/node1`.

```bash
curl localhost:8080/status
curl -X PUT localhost:8080/keys/name -d '{"value":"ashutosh"}'
curl localhost:8080/keys/name
curl -X DELETE localhost:8080/keys/name
```

## Run the cluster

```bash
docker compose up --build
```

This starts three nodes. The first start takes several seconds: node1 elects itself leader, then node2 and node3 join.

| Node | HTTP (on your machine) | Raft (inside the Docker network) |
|---|---|---|
| node1 | `localhost:8081` | `172.28.0.11:7000` |
| node2 | `localhost:8082` | `172.28.0.12:7000` |
| node3 | `localhost:8083` | `172.28.0.13:7000` |

```bash
curl localhost:8081/cluster
curl localhost:8081/status
curl localhost:8082/status

# write through the client, which finds the leader on its own
go run ./client -nodes localhost:8081,localhost:8082,localhost:8083 set name ashutosh

# read it back from the followers (give them a moment to catch up)
sleep 1
curl "localhost:8082/keys/name?stale=true"
curl "localhost:8083/keys/name?stale=true"

# a follower refuses writes
curl -i -X PUT localhost:8082/keys/x -d '{"value":"1"}'      # 503
```

The client takes `-nodes` (comma-separated addresses) and `-retries` (default 10).

Each node has its own volume and a fixed IP on its own network, because Raft saves node addresses in its log and they must not change when a container restarts. If `172.28.0.0/24` clashes with a network you already use, change it in `docker-compose.yml`.

Stop the cluster with `docker compose down`. Add `-v` to delete the volumes and start fresh.

## API

| Request | What it does |
|---|---|
| `PUT /keys/<key>` body `{"value":"..."}` | Set a key (leader only) |
| `GET /keys/<key>` | Read a key (leader only) |
| `GET /keys/<key>?stale=true` | Read from any node. May be slightly behind. |
| `DELETE /keys/<key>` | Delete a key (leader only) |
| `GET /status` | `{"id","state","leader"}`. The state is `leader`, `follower` or `candidate`. |
| `POST /join` body `{"id","addr"}` | Add a node to the cluster (leader only). `addr` is the node's Raft address. |
| `GET /cluster` | List the nodes in the cluster |
| `POST /snapshot` | Force this node to take a snapshot |
| `GET /raft` | Raft stats: state, term, log index, commit index, applied index, snapshot index and term |

| Status code | Meaning |
|---|---|
| 200 | success |
| 400 | empty key, bad JSON, or missing fields |
| 404 | key not found |
| 405 | wrong HTTP method |
| 500 | the command or snapshot failed |
| 503 | this node is not the leader (or Raft is not running) |

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `-id` | `node1` | name of this node |
| `-port` | `8080` | HTTP port |
| `-raft` | `127.0.0.1:7000` | address Raft listens on |
| `-advertise` | empty (same as `-raft`) | address other nodes use to reach this node |
| `-data` | `data/node1` | folder for the Raft log and snapshots |
| `-bootstrap` | off | create a new cluster. Only for the first node. |
| `-join` | none | HTTP address of the leader to join, for example `node1:8080` |
| `-snapshot-threshold` | `0` (Raft's default: 8192) | new log entries before a snapshot |
| `-snapshot-interval` | `0` (Raft's default: 2m) | how often Raft checks whether one is due |
| `-trailing-logs` | `0` (Raft's default: 10240) | old entries to keep after a snapshot |

## Tests

```bash
go test -v ./tests/
go test -race ./tests/
```

The tests cover the store (including 100 concurrent writers), commands, the HTTP handlers, the FSM (apply, snapshot, restore), a real single-node Raft, a real three-node cluster, a leader dying, a cluster with no majority, and snapshots.

A few tests start real Raft nodes on local ports (17101 to 17103, 17201 to 17203, 17301 to 17303) and wait for real elections, so they take several seconds. Those ports must be free.

To see why the mutex matters, remove the `Lock()` and `Unlock()` lines from `Set` in `store/store.go` and run `go test -race ./tests/`.

## What happens when a node dies

With the cluster running:

```bash
bash scripts/failure-test.sh
```

The script kills the leader and times the election, checks that the data survived and writes still work, brings the old leader back and watches it catch up, then stops two nodes to show that writes stop without a majority.

What the cluster does:

1. The followers stop receiving heartbeats from the leader.
2. After the election timeout, one follower becomes a candidate and starts a new term.
3. The other follower votes for it. Two of three is a majority, so it becomes the new leader.
4. The client finds the new leader through `/status` and carries on.
5. When the old leader comes back, it sees a higher term, becomes a follower, and catches up from the new leader.

To see Raft's own account:

```bash
docker compose logs | grep -E 'heartbeat timeout|election won|entering (leader|follower|candidate) state'
```

You can also do it by hand with `docker stop node1` and the client, which retries until it finds the new leader.

## Snapshots and recovery

Every write adds an entry to the Raft log, and the log only grows. A snapshot is a copy of the whole store at one log index. Once it exists, Raft deletes the log entries it covers.

- On restart, a node loads its newest snapshot and replays only the log entries after it.
- A node that has fallen so far behind that the leader has already deleted the entries it needs is sent the whole snapshot instead.

The compose file uses tiny snapshot settings (a threshold of 20 entries, checked every 10 seconds), so snapshots appear after a few dozen writes. Raft's real defaults are much larger.

```bash
docker compose down -v
docker compose up --build -d
bash scripts/snapshot-test.sh
```

The script writes keys and watches `last_log_index` grow, waits for a snapshot, restarts a follower to show it recovering, and brings back a node that fell far behind. By hand:

```bash
curl localhost:8081/raft
curl -X POST localhost:8081/snapshot
docker exec node1 ls -R /data/snapshots
```

