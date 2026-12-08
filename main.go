package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"mini-key-value/raft"
	"mini-key-value/server"
	"mini-key-value/store"
)

func main() {
	port := flag.String("port", "8080", "HTTP port to listen on")
	id := flag.String("id", "node1", "name of this node")
	raftBind := flag.String("raft", "127.0.0.1:7000", "address Raft listens on")
	advertise := flag.String("advertise", "", "address other nodes use to reach this node's Raft (default: same as -raft)")
	dataDir := flag.String("data", "data/node1", "folder for the Raft log and snapshots")
	bootstrap := flag.Bool("bootstrap", false, "set on the FIRST node only: creates a new cluster")
	join := flag.String("join", "", "HTTP address of the leader to join, for example node1:8080")
	snapshotThreshold := flag.Uint64("snapshot-threshold", 0, "take a snapshot after this many new log entries (0 = Raft's default, 8192)")
	snapshotInterval := flag.Duration("snapshot-interval", 0, "how often Raft checks if a snapshot is due, for example 10s (0 = Raft's default, 2m)")
	trailingLogs := flag.Uint64("trailing-logs", 0, "old log entries to keep after a snapshot (0 = Raft's default, 10240)")
	flag.Parse()

	s := store.NewStore()
	fsm := raft.NewFSM(s)

	settings := raft.Settings{}
	settings.ID = *id
	settings.BindAddr = *raftBind
	settings.Advertise = *advertise
	settings.DataDir = *dataDir
	settings.Bootstrap = *bootstrap
	settings.SnapshotThreshold = *snapshotThreshold
	settings.SnapshotInterval = *snapshotInterval
	settings.TrailingLogs = *trailingLogs

	r, firstStart, err := raft.NewNode(settings, fsm)
	if err != nil {
		fmt.Println("could not start raft:", err)
		os.Exit(1)
	}

	srv := server.NewServer(s, *id, *port, r)

	// A node that is new, and was told where to join, asks the leader to add it.
	// On a restart the node is already a member, so it does not join again.
	if *join != "" && firstStart {
		myRaftAddr := *advertise
		if myRaftAddr == "" {
			myRaftAddr = *raftBind
		}
		go joinCluster(*join, *id, myRaftAddr)
	}

	fmt.Println(*id + " running: HTTP on port " + *port + ", Raft on " + *raftBind)
	err = srv.Start()
	if err != nil {
		fmt.Println("server stopped:", err)
	}
}

// joinCluster asks the leader to add this node. It retries, because the leader
// may still be starting up or electing itself.
func joinCluster(leaderAddr string, id string, raftAddr string) {
	data, err := json.Marshal(server.JoinBody{ID: id, Addr: raftAddr})
	if err != nil {
		fmt.Println("could not make the join request:", err)
		return
	}

	client := http.Client{Timeout: 10 * time.Second}

	for attempt := 1; attempt <= 30; attempt++ {
		resp, err := client.Post("http://"+leaderAddr+"/join", "application/json", bytes.NewReader(data))
		if err != nil {
			fmt.Println("join attempt", attempt, "failed:", err)
		} else {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				fmt.Println("joined the cluster through", leaderAddr)
				return
			}
			fmt.Println("join attempt", attempt, "got status", resp.StatusCode)
		}
		time.Sleep(1 * time.Second)
	}

	fmt.Println("gave up joining the cluster")
}
