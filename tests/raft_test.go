package tests

import (
	"strings"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"

	"mini-key-value/raft"
	"mini-key-value/server"
	"mini-key-value/store"
)

// This test starts a REAL single-node Raft and sends writes through it.
// It takes a few seconds, because the node has to elect itself leader first.
func TestSingleNodeRaft(t *testing.T) {
	s := store.NewStore()
	fsm := raft.NewFSM(s)

	// port 0 means "pick any free port"; t.TempDir() is a throwaway data folder
	settings := raft.Settings{}
	settings.ID = "test-node"
	settings.BindAddr = "127.0.0.1:0"
	settings.DataDir = t.TempDir()
	settings.Bootstrap = true

	r, _, err := raft.NewNode(settings, fsm)
	if err != nil {
		t.Fatal("could not start raft:", err)
	}

	// wait up to 10 seconds for the node to become leader
	isLeader := false
	for i := 0; i < 100; i++ {
		if r.State() == hraft.Leader {
			isLeader = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if isLeader == false {
		t.Fatal("node never became leader")
	}

	srv := server.NewServer(s, "test-node", "8080", r)
	h := srv.Handler()

	// a write goes: handler -> raft.Apply -> committed -> FSM.Apply -> store
	rec := send(h, "PUT", "/keys/name", `{"value":"ashutosh"}`)
	if rec.Code != 200 {
		t.Fatalf("PUT: expected 200, got %d", rec.Code)
	}

	rec = send(h, "GET", "/keys/name", "")
	if rec.Code != 200 {
		t.Fatalf("GET: expected 200, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "ashutosh") == false {
		t.Fatal("expected ashutosh, got " + rec.Body.String())
	}

	rec = send(h, "DELETE", "/keys/name", "")
	if rec.Code != 200 {
		t.Fatalf("DELETE: expected 200, got %d", rec.Code)
	}

	rec = send(h, "GET", "/keys/name", "")
	if rec.Code != 404 {
		t.Fatalf("GET after delete: expected 404, got %d", rec.Code)
	}

	// /status now reports the real Raft state
	rec = send(h, "GET", "/status", "")
	if strings.Contains(rec.Body.String(), `"state":"leader"`) == false {
		t.Fatal("expected state leader, got " + rec.Body.String())
	}

	r.Shutdown().Error()
}
