package main

import (
	"fmt"

	"mini-key-value/store"
)

func main() {
	s := store.NewStore()
	s.Set("name", "ashutosh")
	value, found := s.Get("name")
	fmt.Println(value, found)
}
