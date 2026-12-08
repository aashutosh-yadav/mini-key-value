#!/usr/bin/env bash
# Stage 7: failure testing for the 3-node cluster.
#
#   1. start the cluster:   docker compose up --build -d
#   2. run this script:     ./scripts/failure-test.sh
#
# It kills the leader, watches a new one get elected, brings the old one back,
# and then kills two nodes to show that writes stop without a majority.

set -u

PORTS="8081 8082 8083"   # node1, node2, node3 on your machine

say() {
  echo
  echo "=== $1"
}

# prints leader / follower / candidate, or nothing if the node cannot be reached
state_of() {
  curl -s --max-time 2 "localhost:$1/status" | sed -n 's/.*"state":"\([a-z]*\)".*/\1/p'
}

show_states() {
  for port in $PORTS; do
    s=$(state_of "$port")
    if [ -z "$s" ]; then
      s="DOWN"
    fi
    echo "  node$((port - 8080)) (port $port): $s"
  done
}

# prints the port of the first node that says it is the leader
find_leader() {
  for port in $PORTS; do
    if [ "$(state_of "$port")" = "leader" ]; then
      echo "$port"
      return 0
    fi
  done
  return 1
}

# wait_for_leader <max seconds>: prints the leader's port, or returns 1 if none appears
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

# put_key <port> <key> <value>: prints the HTTP status code
put_key() {
  curl -s -o /dev/null -w "%{http_code}" --max-time 15 -X PUT "localhost:$1/keys/$2" -d "{\"value\":\"$3\"}"
}

# get_key <port> <key> [?stale=true]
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
show_states
echo "  the leader is $leader_name"

# ---------------------------------------------------------------
say "Step 1: write a key through the leader"
code=$(put_key "$leader_port" before 1)
echo "  PUT before=1 via $leader_name -> HTTP $code"

# ---------------------------------------------------------------
say "Step 2: kill the leader ($leader_name)"
docker stop "$leader_name" > /dev/null
start=$SECONDS
show_states

new_port=$(wait_for_leader 60) || {
  echo "No new leader appeared within 60 seconds."
  exit 1
}
new_name="node$((new_port - 8080))"
echo "  a new leader appeared after about $((SECONDS - start)) seconds: $new_name"
show_states

# ---------------------------------------------------------------
say "Step 3: did we lose data? can we still write?"
echo "  GET before from the new leader -> $(get_key "$new_port" before)"
code=$(put_key "$new_port" after 2)
echo "  PUT after=2 via $new_name -> HTTP $code"

# ---------------------------------------------------------------
say "Step 4: bring the old leader ($leader_name) back"
docker start "$leader_name" > /dev/null
waited=0
s=""
while [ "$waited" -lt 60 ]; do
  s=$(state_of "$leader_port")
  if [ "$s" = "follower" ]; then
    break
  fi
  sleep 1
  waited=$((waited + 1))
done
echo "  $leader_name is back as: ${s:-unknown} (after about $waited seconds)"

echo "  does it have the write it missed while it was down?"
waited=0
v=""
while [ "$waited" -lt 15 ]; do
  v=$(get_key "$leader_port" after "?stale=true")
  if echo "$v" | grep -q '"value":"2"'; then
    break
  fi
  sleep 1
  waited=$((waited + 1))
done
echo "  GET after (stale) from $leader_name -> $v"
show_states

# ---------------------------------------------------------------
say "Step 5: kill TWO nodes, so only one is left (no majority)"
followers=""
for port in $PORTS; do
  if [ "$port" != "$new_port" ]; then
    followers="$followers node$((port - 8080))"
  fi
done
echo "  stopping:$followers"
# shellcheck disable=SC2086
docker stop $followers > /dev/null

echo "  trying to write through $new_name (this takes a few seconds)..."
code=$(put_key "$new_port" nomajority 3)
echo "  PUT nomajority=3 -> HTTP $code   (anything except 200 is correct)"
show_states

# ---------------------------------------------------------------
say "Step 6: bring them back"
# shellcheck disable=SC2086
docker start $followers > /dev/null
final_port=$(wait_for_leader 60) || {
  echo "No leader after restarting."
  exit 1
}
show_states
echo "  the leader is node$((final_port - 8080))"

echo
echo "Done. To see what Raft itself said, run:"
echo "  docker compose logs | grep -E 'heartbeat timeout|election won|entering (leader|follower|candidate) state'"
