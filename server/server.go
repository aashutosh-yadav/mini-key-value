package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"mini-key-value/store"
)

// Server holds the store and answers HTTP requests.
type Server struct {
	store *store.Store
	id    string // name of this node, for example "node1"
	port  string // port this node listens on, for example "8080"
}

// NewServer makes a server for the given store.
func NewServer(s *store.Store, id string, port string) *Server {
	srv := Server{}
	srv.store = s
	srv.id = id
	srv.port = port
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

// HandleKeys handles GET, PUT and DELETE on /keys/<key>
func (srv *Server) HandleKeys(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/keys/")
	if key == "" {
		http.Error(w, "key is empty", http.StatusBadRequest)
		return
	}

	if r.Method == "GET" {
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
		err = srv.store.Apply(cmd)
		if err != nil {
			http.Error(w, "could not apply command", http.StatusInternalServerError)
			return
		}
		w.Write([]byte("ok\n"))
		return
	}

	if r.Method == "DELETE" {
		cmd := store.Command{Op: "delete", Key: key}
		err := srv.store.Apply(cmd)
		if err != nil {
			http.Error(w, "could not apply command", http.StatusInternalServerError)
			return
		}
		w.Write([]byte("ok\n"))
		return
	}

	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

// HandleStatus tells the caller about this node.
// There is no Raft yet, so this node always says it is the leader.
// In Stage 5 these values will come from Raft.
func (srv *Server) HandleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	status := StatusBody{}
	status.ID = srv.id
	status.State = "leader"
	status.Leader = "localhost:" + srv.port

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
