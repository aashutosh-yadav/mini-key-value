package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mini-key-value/raft"
	"mini-key-value/server"
	"mini-key-value/store"
)

// Write some data, force a snapshot, and check that Raft really saved it.
func TestSnapshotAndStats(t *testing.T) {
	s := store.NewStore()
	fsm := raft.NewFSM(s)

	dataDir := t.TempDir()
	settings := raft.Settings{}
	settings.ID = "test-node"
	settings.BindAddr = "127.0.0.1:0"
	settings.DataDir = dataDir
	settings.Bootstrap = true
	settings.TrailingLogs = 5 // keep only 5 old log entries after a snapshot

	r, _, err := raft.NewNode(settings, fsm)
	if err != nil {
		t.Fatal("could not start raft:", err)
	}
	if waitForLeader(r) == false {
		t.Fatal("node never became leader")
	}

	h := server.NewServer(s, "test-node", "8080", r).Handler()

	// 30 writes means 30 or more entries in the Raft log
	for i := 1; i <= 30; i++ {
		path := fmt.Sprintf("/keys/key%d", i)
		rec := send(h, "PUT", path, `{"value":"v"}`)
		if rec.Code != 200 {
			t.Fatalf("PUT %s: expected 200, got %d", path, rec.Code)
		}
	}
	t.Log("before the snapshot, last_snapshot_index =", r.Stats()["last_snapshot_index"])

	// force a snapshot
	rec := send(h, "POST", "/snapshot", "")
	if rec.Code != 200 {
		t.Fatalf("POST /snapshot: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	after := r.Stats()["last_snapshot_index"]
	t.Log("after the snapshot,  last_snapshot_index =", after)
	if after == "" || after == "0" {
		t.Fatal("expected a snapshot index above 0, got " + after)
	}

	// the snapshot is a real folder on disk
	entries, err := os.ReadDir(filepath.Join(dataDir, "snapshots"))
	if err != nil || len(entries) == 0 {
		t.Fatal("expected a snapshot to be saved in the snapshots folder")
	}

	// /raft reports the same number
	rec = send(h, "GET", "/raft", "")
	if rec.Code != 200 {
		t.Fatalf("GET /raft: expected 200, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `"last_snapshot_index":"`+after+`"`) == false {
		t.Fatal("expected /raft to report last_snapshot_index " + after + ", got " + rec.Body.String())
	}

	// asking again with nothing new is not an error
	rec = send(h, "POST", "/snapshot", "")
	if rec.Code != 200 {
		t.Fatalf("second POST /snapshot: expected 200, got %d", rec.Code)
	}

	// taking a snapshot does not change the data
	rec = send(h, "GET", "/keys/key30", "")
	if rec.Code != 200 {
		t.Fatalf("GET key30 after the snapshot: expected 200, got %d", rec.Code)
	}

	r.Shutdown().Error()
}

// POST /snapshot and GET /raft only work with the right method.
func TestSnapshotEndpointMethods(t *testing.T) {
	h := newTestHandler() // no Raft inside

	rec := send(h, "GET", "/snapshot", "")
	if rec.Code != 405 {
		t.Fatalf("GET /snapshot: expected 405, got %d", rec.Code)
	}

	rec = send(h, "POST", "/raft", "")
	if rec.Code != 405 {
		t.Fatalf("POST /raft: expected 405, got %d", rec.Code)
	}

	// without Raft there is nothing to snapshot
	rec = send(h, "POST", "/snapshot", "")
	if rec.Code != 503 {
		t.Fatalf("POST /snapshot without raft: expected 503, got %d", rec.Code)
	}
}
