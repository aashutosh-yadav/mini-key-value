package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"

	hraft "github.com/hashicorp/raft"

	"mini-key-value/raft"
	"mini-key-value/store"
)

// fakeSink stands in for the file Raft would write a snapshot into.
type fakeSink struct {
	bytes.Buffer
}

func (f *fakeSink) ID() string    { return "fake" }
func (f *fakeSink) Cancel() error { return nil }
func (f *fakeSink) Close() error  { return nil }

func TestFSMApplySet(t *testing.T) {
	s := store.NewStore()
	fsm := raft.NewFSM(s)

	cmd := store.Command{Op: "set", Key: "a", Value: "1"}
	data, err := json.Marshal(cmd)
	if err != nil {
		t.Fatal("could not make json")
	}

	result := fsm.Apply(&hraft.Log{Data: data})
	if result != nil {
		t.Fatal("expected nil result, the command should work")
	}

	value, found := s.Get("a")
	if found == false || value != "1" {
		t.Fatal("expected a to be 1")
	}
}

func TestFSMApplyBadData(t *testing.T) {
	s := store.NewStore()
	fsm := raft.NewFSM(s)

	result := fsm.Apply(&hraft.Log{Data: []byte("this is not json")})
	if result == nil {
		t.Fatal("expected an error for bad data")
	}
}

func TestFSMSnapshotAndRestore(t *testing.T) {
	// a store with some data
	s1 := store.NewStore()
	s1.Set("a", "1")
	s1.Set("b", "2")
	fsm1 := raft.NewFSM(s1)

	// take a snapshot and write it into the fake sink
	snap, err := fsm1.Snapshot()
	if err != nil {
		t.Fatal("snapshot failed")
	}
	sink := &fakeSink{}
	err = snap.Persist(sink)
	if err != nil {
		t.Fatal("persist failed")
	}
	snap.Release()

	// a brand new, empty store restores from that snapshot
	s2 := store.NewStore()
	fsm2 := raft.NewFSM(s2)
	err = fsm2.Restore(io.NopCloser(bytes.NewReader(sink.Bytes())))
	if err != nil {
		t.Fatal("restore failed")
	}

	value, found := s2.Get("a")
	if found == false || value != "1" {
		t.Fatal("expected a to be 1 after restore")
	}
	value, found = s2.Get("b")
	if found == false || value != "2" {
		t.Fatal("expected b to be 2 after restore")
	}
}

func TestFSMRestoreReplacesData(t *testing.T) {
	s := store.NewStore()
	s.Set("old", "1")
	fsm := raft.NewFSM(s)

	snapshotJSON := []byte(`{"new":"2"}`)
	err := fsm.Restore(io.NopCloser(bytes.NewReader(snapshotJSON)))
	if err != nil {
		t.Fatal("restore failed")
	}

	_, found := s.Get("old")
	if found == true {
		t.Fatal("expected old key to be gone after restore")
	}
	value, found := s.Get("new")
	if found == false || value != "2" {
		t.Fatal("expected new to be 2")
	}
}
