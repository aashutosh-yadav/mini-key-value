package raft

import (
	"os"
	"path/filepath"
	"time"

	hraft "github.com/hashicorp/raft"
	raftboltdb "github.com/hashicorp/raft-boltdb/v2"
)

// NewNode creates and starts one Raft node.
//
//	id       : the unique name of this node, for example "node1"
//	raftAddr : the address Raft uses to talk to other nodes, for example "127.0.0.1:7000"
//	dataDir  : a folder where Raft keeps its log and snapshots
//	fsm      : our store wrapped for Raft
func NewNode(id string, raftAddr string, dataDir string, fsm *FSM) (*hraft.Raft, error) {
	// 1. Config: the only thing we must set is this node's name.
	config := hraft.DefaultConfig()
	config.LocalID = hraft.ServerID(id)

	// 2. Make sure the data folder exists.
	err := os.MkdirAll(dataDir, 0755)
	if err != nil {
		return nil, err
	}

	// 3. LogStore + StableStore: one BoltDB file holds the log, the term and our vote.
	logStore, err := raftboltdb.NewBoltStore(filepath.Join(dataDir, "raft.db"))
	if err != nil {
		return nil, err
	}

	// 4. SnapshotStore: keeps the 2 newest snapshots as files in dataDir/snapshots.
	snapStore, err := hraft.NewFileSnapshotStore(dataDir, 2, os.Stderr)
	if err != nil {
		return nil, err
	}

	// 5. Transport: how nodes send messages to each other, over TCP.
	transport, err := hraft.NewTCPTransport(raftAddr, nil, 3, 10*time.Second, os.Stderr)
	if err != nil {
		return nil, err
	}

	// 6. Is this a restart? If the data folder already has Raft state, we must NOT bootstrap again.
	hasState, err := hraft.HasExistingState(logStore, logStore, snapStore)
	if err != nil {
		return nil, err
	}

	// 7. Create the Raft node. It starts running in the background.
	r, err := hraft.NewRaft(config, fsm, logStore, logStore, snapStore, transport)
	if err != nil {
		return nil, err
	}

	// 8. First start only: create a cluster that contains just this node.
	//    With one voter, the node elects itself leader.
	if hasState == false {
		cluster := hraft.Configuration{}
		cluster.Servers = []hraft.Server{
			{ID: config.LocalID, Address: transport.LocalAddr()},
		}
		err = r.BootstrapCluster(cluster).Error()
		if err != nil {
			return nil, err
		}
	}

	return r, nil
}
