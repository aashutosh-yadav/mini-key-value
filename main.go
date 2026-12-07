package main

import (
	"flag"
	"fmt"

	"mini-key-value/server"
	"mini-key-value/store"
)

func main() {
	port := flag.String("port", "8080", "port to listen on")
	id := flag.String("id", "node1", "name of this node")
	flag.Parse()

	s := store.NewStore()
	srv := server.NewServer(s, *id, *port)

	fmt.Println(*id + " running on port " + *port)
	err := srv.Start()
	if err != nil {
		fmt.Println("server stopped:", err)
	}
}
