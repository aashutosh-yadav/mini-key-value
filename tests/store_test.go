package tests

import (
	"strconv"
	"sync"
	"testing"

	"mini-key-value/store"
)

func TestSetAndGet(t *testing.T) {
	s := store.NewStore()
	s.Set("a", "1")

	value, found := s.Get("a")
	if found == false {
		t.Fatal("expected key a to exist")
	}
	if value != "1" {
		t.Fatal("expected 1, got " + value)
	}
}

func TestGetMissingKey(t *testing.T) {
	s := store.NewStore()

	_, found := s.Get("nothing")
	if found == true {
		t.Fatal("expected key to be missing")
	}
}

func TestOverwrite(t *testing.T) {
	s := store.NewStore()
	s.Set("a", "1")
	s.Set("a", "2")

	value, _ := s.Get("a")
	if value != "2" {
		t.Fatal("expected 2, got " + value)
	}
}

func TestDelete(t *testing.T) {
	s := store.NewStore()
	s.Set("a", "1")
	s.Delete("a")

	_, found := s.Get("a")
	if found == true {
		t.Fatal("expected key a to be deleted")
	}
}

func TestManyWritersAtOnce(t *testing.T) {
	s := store.NewStore()
	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(n int) {
			s.Set("key"+strconv.Itoa(n), "value")
			wg.Done()
		}(i)
	}

	wg.Wait()

	_, found := s.Get("key99")
	if found == false {
		t.Fatal("expected key99 to exist")
	}
}
