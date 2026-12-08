package raft

import (
	"encoding/json"
	"fmt"
	"io"

	hraft "github.com/hashicorp/raft"

	"mini-key-value/store"
)

// FSM is our store wrapped so that Raft can drive it.
// Raft calls Apply, Snapshot and Restore. We never call them ourselves.
type FSM struct {
	store *store.Store
}

// NewFSM wraps a store.
func NewFSM(s *store.Store) *FSM {
	f := FSM{}
	f.store = s
	return &f
}

// Apply is called by Raft AFTER a command is committed (a majority has it).
// It runs on every node, in the same order, and must always give the same result.
// log.Data holds the bytes we gave to raft.Apply: a Command turned into JSON.
func (f *FSM) Apply(log *hraft.Log) interface{} {
	var cmd store.Command
	err := json.Unmarshal(log.Data, &cmd)
	if err != nil {
		return err
	}

	fmt.Println("FSM apply:", cmd.Op, cmd.Key)

	return f.store.Apply(cmd)
}

// Snapshot is called by Raft when it wants to shrink its log.
// It must be FAST: just copy the data. The slow writing happens later in Persist.
func (f *FSM) Snapshot() (hraft.FSMSnapshot, error) {
	snap := Snapshot{}
	snap.data = f.store.GetAll()
	fmt.Println("FSM snapshot: copied", len(snap.data), "keys")
	return &snap, nil
}

// Restore is called by Raft to load a snapshot, for example after a restart.
// It replaces everything in the store.
func (f *FSM) Restore(reader io.ReadCloser) error {
	data := make(map[string]string)
	err := json.NewDecoder(reader).Decode(&data)
	reader.Close()
	if err != nil {
		return err
	}

	f.store.ReplaceAll(data)
	fmt.Println("FSM restore: loaded", len(data), "keys from a snapshot")
	return nil
}

// Snapshot is a copy of the store taken at one moment.
type Snapshot struct {
	data map[string]string
}

// Persist writes the copy to disk. Raft gives us a sink to write into.
func (s *Snapshot) Persist(sink hraft.SnapshotSink) error {
	bytes, err := json.Marshal(s.data)
	if err != nil {
		sink.Cancel()
		return err
	}

	_, err = sink.Write(bytes)
	if err != nil {
		sink.Cancel()
		return err
	}

	return sink.Close()
}

// Release is called when Raft is done with the snapshot. Nothing to clean up.
func (s *Snapshot) Release() {
}
