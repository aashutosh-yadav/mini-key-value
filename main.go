package main

import (
	"flag"
	"fmt"

	"mini-key-value/server"
	"mini-key-value/store"
)

func main() {
	port := flag.String("port", "8080", "port to listen on")
	flag.Parse()

	s := store.NewStore()
	srv := server.NewServer(s)

	fmt.Println("server running on port " + *port)
	err := srv.Start(*port)
	if err != nil {
		fmt.Println("server stopped:", err)
	}
}
