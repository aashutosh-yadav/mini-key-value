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

// waitForLeader waits up to 10 seconds for a node to become leader.
func waitForLeader(r *hraft.Raft) bool {
	for i := 0; i < 100; i++ {
		if r.State() == hraft.Leader {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// waitForKey waits up to 5 seconds for a store to contain key = want.
func waitForKey(s *store.Store, key string, want string) bool {
	for i := 0; i < 50; i++ {
		value, found := s.Get(key)
		if found && value == want {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// makeNode starts one Raft node on a fixed local port.
func makeNode(t *testing.T, id string, raftAddr string, bootstrap bool) (*store.Store, *hraft.Raft) {
	s := store.NewStore()
	fsm := raft.NewFSM(s)

	settings := raft.Settings{}
	settings.ID = id
	settings.BindAddr = raftAddr
	settings.DataDir = t.TempDir()
	settings.Bootstrap = bootstrap

	r, _, err := raft.NewNode(settings, fsm)
	if err != nil {
		t.Fatal("could not start "+id+":", err)
	}
	return s, r
}

// This test builds a real 3-node cluster inside one process.
func TestThreeNodeCluster(t *testing.T) {
	store1, r1 := makeNode(t, "node1", "127.0.0.1:17101", true)
	store2, r2 := makeNode(t, "node2", "127.0.0.1:17102", false)
	store3, r3 := makeNode(t, "node3", "127.0.0.1:17103", false)

	h1 := server.NewServer(store1, "node1", "8080", r1).Handler()
	h2 := server.NewServer(store2, "node2", "8080", r2).Handler()
	h3 := server.NewServer(store3, "node3", "8080", r3).Handler()
	_ = h3

	// node1 was bootstrapped, so it elects itself leader
	if waitForLeader(r1) == false {
		t.Fatal("node1 never became leader")
	}

	// node2 and node3 join through the leader
	rec := send(h1, "POST", "/join", `{"id":"node2","addr":"127.0.0.1:17102"}`)
	if rec.Code != 200 {
		t.Fatalf("join node2: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = send(h1, "POST", "/join", `{"id":"node3","addr":"127.0.0.1:17103"}`)
	if rec.Code != 200 {
		t.Fatalf("join node3: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// the leader lists all three members
	rec = send(h1, "GET", "/cluster", "")
	body := rec.Body.String()
	if strings.Contains(body, "node1") == false || strings.Contains(body, "node2") == false || strings.Contains(body, "node3") == false {
		t.Fatal("expected node1, node2 and node3 in the cluster, got " + body)
	}

	// a write on the leader...
	rec = send(h1, "PUT", "/keys/name", `{"value":"ashutosh"}`)
	if rec.Code != 200 {
		t.Fatalf("PUT on leader: expected 200, got %d", rec.Code)
	}

	// ...shows up in the followers' own stores, because their FSMs apply it too
	if waitForKey(store2, "name", "ashutosh") == false {
		t.Fatal("node2 never received the write")
	}
	if waitForKey(store3, "name", "ashutosh") == false {
		t.Fatal("node3 never received the write")
	}

	// a follower refuses writes
	rec = send(h2, "PUT", "/keys/other", `{"value":"x"}`)
	if rec.Code != 503 {
		t.Fatalf("PUT on follower: expected 503, got %d", rec.Code)
	}

	// a follower refuses normal reads...
	rec = send(h2, "GET", "/keys/name", "")
	if rec.Code != 503 {
		t.Fatalf("GET on follower: expected 503, got %d", rec.Code)
	}

	// ...but answers if we accept possibly old data
	rec = send(h2, "GET", "/keys/name?stale=true", "")
	if rec.Code != 200 {
		t.Fatalf("stale GET on follower: expected 200, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "ashutosh") == false {
		t.Fatal("expected ashutosh from the follower, got " + rec.Body.String())
	}

	r1.Shutdown().Error()
	r2.Shutdown().Error()
	r3.Shutdown().Error()
}
