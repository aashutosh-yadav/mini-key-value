package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	hraft "github.com/hashicorp/raft"

	"mini-key-value/store"
)

// ErrNotLeader means this node cannot accept the request, because only the leader can.
var ErrNotLeader = errors.New("not the leader")

// Server holds the store and answers HTTP requests.
type Server struct {
	store *store.Store
	raft  *hraft.Raft // nil means "no cluster": writes go straight to the store
	id    string      // name of this node, for example "node1"
	port  string      // HTTP port this node listens on, for example "8080"
}

// NewServer makes a server. Pass nil for r to run without Raft (the Stage 2 to 4 way).
func NewServer(s *store.Store, id string, port string, r *hraft.Raft) *Server {
	srv := Server{}
	srv.store = s
	srv.id = id
	srv.port = port
	srv.raft = r
	return &srv
}

// ValueBody is the JSON used for PUT requests and GET responses: {"value":"abc"}
type ValueBody struct {
	Value string `json:"value"`
}

// StatusBody is the JSON returned by /status.
type StatusBody struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Leader string `json:"leader"`
}

// isLeader says whether this node may handle the request.
func (srv *Server) isLeader() bool {
	if srv.raft == nil {
		return true
	}
	return srv.raft.State() == hraft.Leader
}

// writeCommand sends a write to Raft, or straight to the store if there is no Raft.
func (srv *Server) writeCommand(cmd store.Command) error {
	if srv.raft == nil {
		return srv.store.Apply(cmd)
	}

	if srv.isLeader() == false {
		return ErrNotLeader
	}

	// Raft only moves bytes, so turn the Command into JSON.
	data, err := json.Marshal(cmd)
	if err != nil {
		return err
	}

	// Apply hands the bytes to Raft and gives back a "future".
	future := srv.raft.Apply(data, 5*time.Second)

	// Error() waits until the entry is committed AND our FSM has applied it.
	err = future.Error()
	if err != nil {
		return err
	}

	// Response() is whatever FSM.Apply returned. nil means it worked.
	response := future.Response()
	if response != nil {
		return errors.New("the state machine rejected the command")
	}

	return nil
}

// replyWriteError turns a failed write into a status code.
func replyWriteError(w http.ResponseWriter, err error) {
	if err == ErrNotLeader || err == hraft.ErrNotLeader {
		http.Error(w, "not the leader", http.StatusServiceUnavailable)
		return
	}
	http.Error(w, "could not apply command", http.StatusInternalServerError)
}

// HandleKeys handles GET, PUT and DELETE on /keys/<key>
func (srv *Server) HandleKeys(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/keys/")
	if key == "" {
		http.Error(w, "key is empty", http.StatusBadRequest)
		return
	}

	if r.Method == "GET" {
		// Reads go straight to the store, but only on the leader,
		// because a follower can be a little behind.
		if srv.isLeader() == false {
			http.Error(w, "not the leader", http.StatusServiceUnavailable)
			return
		}
		value, found := srv.store.Get(key)
		if found == false {
			http.Error(w, "key not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(ValueBody{Value: value})
		return
	}

	if r.Method == "PUT" {
		var body ValueBody
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		cmd := store.Command{Op: "set", Key: key, Value: body.Value}
		err = srv.writeCommand(cmd)
		if err != nil {
			replyWriteError(w, err)
			return
		}
		w.Write([]byte("ok\n"))
		return
	}

	if r.Method == "DELETE" {
		cmd := store.Command{Op: "delete", Key: key}
		err := srv.writeCommand(cmd)
		if err != nil {
			replyWriteError(w, err)
			return
		}
		w.Write([]byte("ok\n"))
		return
	}

	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

// HandleStatus tells the caller about this node.
// With Raft, the state is real: leader, follower or candidate.
func (srv *Server) HandleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	status := StatusBody{}
	status.ID = srv.id

	if srv.raft == nil {
		// no Raft: the old placeholder answer
		status.State = "leader"
		status.Leader = "localhost:" + srv.port
	} else {
		status.State = strings.ToLower(srv.raft.State().String())
		status.Leader = string(srv.raft.Leader()) // this is the leader's RAFT address
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

// Handler connects each URL to its function.
// Tests use this directly, without starting a real server.
func (srv *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/keys/", srv.HandleKeys)
	mux.HandleFunc("/status", srv.HandleStatus)
	return mux
}

// Start begins listening. It runs until the program stops.
func (srv *Server) Start() error {
	return http.ListenAndServe(":"+srv.port, srv.Handler())
}
