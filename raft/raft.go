package raft

import (
	"net"
	"os"
	"path/filepath"
	"time"

	hraft "github.com/hashicorp/raft"
	raftboltdb "github.com/hashicorp/raft-boltdb/v2"
)

// Settings holds everything NewNode needs to know about this node.
type Settings struct {
	ID        string // unique name of this node, for example "node1"
	BindAddr  string // the address we listen on, for example "0.0.0.0:7000"
	Advertise string // the address OTHER nodes use to reach us, for example "172.28.0.11:7000". Empty means same as BindAddr
	DataDir   string // folder for the Raft log and snapshots
	Bootstrap bool   // true only for the very first node of a brand new cluster

	// Snapshot settings. Leave them at 0 to use Raft's defaults.
	SnapshotThreshold uint64        // take a snapshot after this many new log entries (default 8192)
	SnapshotInterval  time.Duration // how often Raft checks whether a snapshot is due (default 2 minutes)
	TrailingLogs      uint64        // old log entries to keep after a snapshot (default 10240)
}

// NewNode creates and starts one Raft node.
// The bool it returns is true if this is the first start (the data folder was empty).
func NewNode(settings Settings, fsm *FSM) (*hraft.Raft, bool, error) {
	// 1. Config: the only thing we must set is this node's name.
	config := hraft.DefaultConfig()
	config.LocalID = hraft.ServerID(settings.ID)

	// Snapshot settings: only change Raft's defaults if we were given a value.
	if settings.SnapshotThreshold > 0 {
		config.SnapshotThreshold = settings.SnapshotThreshold
	}
	if settings.SnapshotInterval > 0 {
		config.SnapshotInterval = settings.SnapshotInterval
	}
	if settings.TrailingLogs > 0 {
		config.TrailingLogs = settings.TrailingLogs
	}

	// 2. Make sure the data folder exists.
	err := os.MkdirAll(settings.DataDir, 0755)
	if err != nil {
		return nil, false, err
	}

	// 3. LogStore + StableStore: one BoltDB file holds the log, the term and our vote.
	logStore, err := raftboltdb.NewBoltStore(filepath.Join(settings.DataDir, "raft.db"))
	if err != nil {
		return nil, false, err
	}

	// 4. SnapshotStore: keeps the 2 newest snapshots as files in DataDir/snapshots.
	snapStore, err := hraft.NewFileSnapshotStore(settings.DataDir, 2, os.Stderr)
	if err != nil {
		return nil, false, err
	}

	// 5. Transport: how nodes send messages to each other, over TCP.
	//    BindAddr is where we listen. Advertise is the address we tell the others to use.
	//    In Docker we listen on 0.0.0.0 but must advertise the container's real address.
	var advertise net.Addr
	if settings.Advertise != "" {
		tcpAddr, err := net.ResolveTCPAddr("tcp", settings.Advertise)
		if err != nil {
			return nil, false, err
		}
		advertise = tcpAddr
	}
	transport, err := hraft.NewTCPTransport(settings.BindAddr, advertise, 3, 10*time.Second, os.Stderr)
	if err != nil {
		return nil, false, err
	}

	// 6. Is this a restart? If the data folder already has Raft state, it is.
	hasState, err := hraft.HasExistingState(logStore, logStore, snapStore)
	if err != nil {
		return nil, false, err
	}
	firstStart := hasState == false

	// 7. Create the Raft node. It starts running in the background.
	r, err := hraft.NewRaft(config, fsm, logStore, logStore, snapStore, transport)
	if err != nil {
		return nil, false, err
	}

	// 8. Only the very first node of a new cluster is bootstrapped.
	//    It creates a cluster that contains just itself, so it elects itself leader.
	//    Every other node starts EMPTY and waits to be added by the leader (AddVoter).
	if firstStart && settings.Bootstrap {
		cluster := hraft.Configuration{}
		cluster.Servers = []hraft.Server{
			{ID: config.LocalID, Address: transport.LocalAddr()},
		}
		err = r.BootstrapCluster(cluster).Error()
		if err != nil {
			return nil, false, err
		}
	}

	return r, firstStart, nil
}
