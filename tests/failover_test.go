package tests

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"

	"mini-key-value/server"
	"mini-key-value/store"
)

// testCluster holds three nodes that run inside the test.
type testCluster struct {
	stores   []*store.Store
	rafts    []*hraft.Raft
	handlers []http.Handler
}

// startThreeNodes starts node1 (bootstrapped) and joins node2 and node3 to it.
// Raft uses ports basePort, basePort+1 and basePort+2.
func startThreeNodes(t *testing.T, basePort int) *testCluster {
	c := &testCluster{}

	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("node%d", i+1)
		addr := fmt.Sprintf("127.0.0.1:%d", basePort+i)
		s, r := makeNode(t, id, addr, i == 0)
		c.stores = append(c.stores, s)
		c.rafts = append(c.rafts, r)
		c.handlers = append(c.handlers, server.NewServer(s, id, "8080", r).Handler())
	}

	if waitForLeader(c.rafts[0]) == false {
		t.Fatal("node1 never became leader")
	}

	for i := 1; i < 3; i++ {
		body := fmt.Sprintf(`{"id":"node%d","addr":"127.0.0.1:%d"}`, i+1, basePort+i)
		rec := send(c.handlers[0], "POST", "/join", body)
		if rec.Code != 200 {
			t.Fatalf("join node%d: expected 200, got %d: %s", i+1, rec.Code, rec.Body.String())
		}
	}

	return c
}

// waitForAnyLeader waits up to 15 seconds for some node (other than skip) to become leader.
// It returns the index of that node, or -1.
func waitForAnyLeader(rafts []*hraft.Raft, skip int) int {
	for i := 0; i < 150; i++ {
		for n, r := range rafts {
			if n == skip {
				continue
			}
			if r.State() == hraft.Leader {
				return n
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return -1
}

// Kill the leader. The other two nodes should elect a new one, keep the old data,
// and keep accepting writes.
func TestLeaderDies(t *testing.T) {
	c := startThreeNodes(t, 17201)

	rec := send(c.handlers[0], "PUT", "/keys/before", `{"value":"1"}`)
	if rec.Code != 200 {
		t.Fatalf("PUT before: expected 200, got %d", rec.Code)
	}
	if waitForKey(c.stores[1], "before", "1") == false || waitForKey(c.stores[2], "before", "1") == false {
		t.Fatal("the followers never received the first write")
	}

	// the leader dies
	c.rafts[0].Shutdown().Error()

	newLeader := waitForAnyLeader(c.rafts, 0)
	if newLeader == -1 {
		t.Fatal("no new leader was elected after the old leader died")
	}

	// the data written before the crash is still there
	value, found := c.stores[newLeader].Get("before")
	if found == false || value != "1" {
		t.Fatal("the new leader lost the data written before the crash")
	}

	// the new leader accepts writes (2 of the 3 nodes are still a majority)
	rec = send(c.handlers[newLeader], "PUT", "/keys/after", `{"value":"2"}`)
	if rec.Code != 200 {
		t.Fatalf("PUT after: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// and the other surviving node gets it too (newLeader is 1 or 2, so the other is 3 - newLeader)
	other := 3 - newLeader
	if waitForKey(c.stores[other], "after", "2") == false {
		t.Fatal("the other surviving node never received the write")
	}

	c.rafts[1].Shutdown().Error()
	c.rafts[2].Shutdown().Error()
}

// Kill both followers. The leader no longer has a majority, so it must refuse to commit.
func TestNoMajorityNoWrites(t *testing.T) {
	c := startThreeNodes(t, 17301)

	c.rafts[1].Shutdown().Error()
	c.rafts[2].Shutdown().Error()

	// This takes a few seconds: the leader tries, cannot reach a majority, and gives up.
	rec := send(c.handlers[0], "PUT", "/keys/x", `{"value":"1"}`)
	if rec.Code == 200 {
		t.Fatal("a write must not succeed without a majority")
	}

	// The write was never committed, so the FSM never applied it.
	_, found := c.stores[0].Get("x")
	if found == true {
		t.Fatal("the store contains a value that was never committed")
	}

	c.rafts[0].Shutdown().Error()
}
