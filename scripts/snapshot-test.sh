#!/usr/bin/env bash
# Stage 8: snapshots, log compaction and recovery.
#
#   1. start the cluster:   docker compose up --build -d
#      (docker-compose.yml uses tiny snapshot settings so this finishes quickly)
#   2. run this script:     bash scripts/snapshot-test.sh
#
# It shows the Raft log growing, a snapshot compacting it, a node restarting,
# and a node that fell far behind being caught up with a snapshot.

set -u

PORTS="8081 8082 8083"   # node1, node2, node3 on your machine

say() {
  echo
  echo "=== $1"
}

state_of() {
  curl -s --max-time 2 "localhost:$1/status" | sed -n 's/.*"state":"\([a-z]*\)".*/\1/p'
}

find_leader() {
  for port in $PORTS; do
    if [ "$(state_of "$port")" = "leader" ]; then
      echo "$port"
      return 0
    fi
  done
  return 1
}

wait_for_leader() {
  local waited=0
  local leader=""
  while [ "$waited" -lt "$1" ]; do
    leader=$(find_leader)
    if [ -n "$leader" ]; then
      echo "$leader"
      return 0
    fi
    sleep 1
    waited=$((waited + 1))
  done
  return 1
}

# stat_of <port> <name>: one number from GET /raft
stat_of() {
  curl -s --max-time 3 "localhost:$1/raft" | sed -n "s/.*\"$2\":\"\([0-9a-z]*\)\".*/\1/p"
}

show_stats() {
  echo "  node$(($1 - 8080)): last_log_index=$(stat_of "$1" last_log_index)  commit_index=$(stat_of "$1" commit_index)  applied_index=$(stat_of "$1" applied_index)  last_snapshot_index=$(stat_of "$1" last_snapshot_index)"
}

put_key() {
  curl -s -o /dev/null -w "%{http_code}" --max-time 15 -X PUT "localhost:$1/keys/$2" -d "{\"value\":\"$3\"}"
}

get_key() {
  curl -s --max-time 5 "localhost:$1/keys/$2${3:-}"
}

# ---------------------------------------------------------------
say "Step 0: is the cluster up?"
leader_port=$(wait_for_leader 60) || {
  echo "No leader found. Start the cluster first:  docker compose up --build -d"
  exit 1
}
leader_name="node$((leader_port - 8080))"
echo "  the leader is $leader_name"

follower_ports=()
for port in $PORTS; do
  if [ "$port" != "$leader_port" ]; then
    follower_ports+=("$port")
  fi
done
restart_port=${follower_ports[0]}
restart_name="node$((restart_port - 8080))"
lag_port=${follower_ports[1]}
lag_name="node$((lag_port - 8080))"

echo "  Raft numbers on the leader right now:"
show_stats "$leader_port"

# ---------------------------------------------------------------
say "Step 1: write 50 keys. Every write is one more entry in the Raft log."
for i in $(seq 1 50); do
  put_key "$leader_port" "key$i" "$i" > /dev/null
done
show_stats "$leader_port"
echo "  (last_log_index grew. The snapshot index shows how much of the log is covered by a snapshot.)"

# ---------------------------------------------------------------
say "Step 2: wait for Raft to take a snapshot by itself (threshold 20, checked about every 10 seconds)"
waited=0
snap=""
while [ "$waited" -lt 45 ]; do
  snap=$(stat_of "$leader_port" last_snapshot_index)
  if [ -n "$snap" ] && [ "$snap" != "0" ]; then
    break
  fi
  sleep 1
  waited=$((waited + 1))
done
if [ -z "$snap" ] || [ "$snap" = "0" ]; then
  echo "  no automatic snapshot after 45 seconds, forcing one with POST /snapshot"
  curl -s -X POST "localhost:$leader_port/snapshot"
else
  echo "  Raft took a snapshot by itself after about $waited seconds"
fi
show_stats "$leader_port"
echo "  snapshot files on $leader_name:"
docker exec "$leader_name" ls -R /data/snapshots

# ---------------------------------------------------------------
say "Step 3: restart $restart_name and see it recover from its snapshot and log"
curl -s -X POST "localhost:$restart_port/snapshot"
docker restart "$restart_name" > /dev/null
waited=0
s=""
while [ "$waited" -lt 60 ]; do
  s=$(state_of "$restart_port")
  if [ "$s" = "follower" ]; then
    break
  fi
  sleep 1
  waited=$((waited + 1))
done
echo "  $restart_name is back as: ${s:-unknown} (after about $waited seconds)"
echo "  GET key50 from $restart_name -> $(get_key "$restart_port" key50 "?stale=true")"
echo "  what its FSM said when it started:"
docker logs "$restart_name" 2>&1 | grep -E "FSM restore" | tail -n 3
show_stats "$restart_port"

# ---------------------------------------------------------------
say "Step 4: let $lag_name fall far behind"
docker stop "$lag_name" > /dev/null
echo "  $lag_name is down. Writing 100 more keys without it..."
for i in $(seq 1 100); do
  put_key "$leader_port" "late$i" "$i" > /dev/null
done
echo "  forcing a snapshot on the leader, so it deletes the old log entries $lag_name still needs"
curl -s -X POST "localhost:$leader_port/snapshot"
show_stats "$leader_port"

# ---------------------------------------------------------------
say "Step 5: bring $lag_name back. It cannot be caught up from the log any more."
docker start "$lag_name" > /dev/null
target=$(stat_of "$leader_port" commit_index)
waited=0
applied=""
while [ "$waited" -lt 60 ]; do
  applied=$(stat_of "$lag_port" applied_index)
  if [ -n "$applied" ] && [ "$applied" = "$target" ]; then
    break
  fi
  sleep 1
  waited=$((waited + 1))
done
echo "  after about $waited seconds: $lag_name applied_index=${applied:-unknown}, the leader's commit_index=$target"
echo "  GET late100 from $lag_name -> $(get_key "$lag_port" late100 "?stale=true")"
echo "  what $lag_name logged about snapshots:"
docker logs "$lag_name" 2>&1 | grep -iE "snapshot|FSM restore" | tail -n 8
show_stats "$lag_port"

echo
echo "Done. For Raft's own account of it:"
echo "  docker compose logs | grep -iE 'snapshot|compact'"
