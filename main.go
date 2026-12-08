package main

import (
	"flag"
	"fmt"
	"os"

	"mini-key-value/raft"
	"mini-key-value/server"
	"mini-key-value/store"
)

func main() {
	port := flag.String("port", "8080", "HTTP port to listen on")
	id := flag.String("id", "node1", "name of this node")
	raftAddr := flag.String("raft", "127.0.0.1:7000", "address Raft uses to talk to other nodes")
	dataDir := flag.String("data", "data/node1", "folder for the Raft log and snapshots")
	flag.Parse()

	s := store.NewStore()
	fsm := raft.NewFSM(s)

	r, err := raft.NewNode(*id, *raftAddr, *dataDir, fsm)
	if err != nil {
		fmt.Println("could not start raft:", err)
		os.Exit(1)
	}

	srv := server.NewServer(s, *id, *port, r)

	fmt.Println(*id + " running: HTTP on port " + *port + ", Raft on " + *raftAddr)
	err = srv.Start()
	if err != nil {
		fmt.Println("server stopped:", err)
	}
}
