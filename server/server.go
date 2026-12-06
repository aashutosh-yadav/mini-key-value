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
}

// NewServer makes a server for the given store.
func NewServer(s *store.Store) *Server {
	srv := Server{}
	srv.store = s
	return &srv
}

// ValueBody is the JSON we expect in a PUT request: {"value":"abc"}
type ValueBody struct {
	Value string `json:"value"`
}

// HandleKeys handles GET, PUT and DELETE on /keys/<key>
func (srv *Server) HandleKeys(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/keys/")

	if r.Method == "GET" {
		value, found := srv.store.Get(key)
		if found == false {
			w.Write([]byte("key not found\n"))
			return
		}
		w.Write([]byte(value + "\n"))
		return
	}

	if r.Method == "PUT" {
		var body ValueBody
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			w.Write([]byte("bad json\n"))
			return
		}
		cmd := store.Command{Op: "set", Key: key, Value: body.Value}
		srv.store.Apply(cmd)
		w.Write([]byte("ok\n"))
		return
	}

	if r.Method == "DELETE" {
		cmd := store.Command{Op: "delete", Key: key}
		srv.store.Apply(cmd)
		w.Write([]byte("ok\n"))
		return
	}

	w.Write([]byte("method not supported\n"))
}

// Start begins listening on the given port. It runs until the program stops.
func (srv *Server) Start(port string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/keys/", srv.HandleKeys)
	return http.ListenAndServe(":"+port, mux)
}
