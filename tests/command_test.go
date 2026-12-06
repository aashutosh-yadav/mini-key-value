package tests

import (
	"testing"

	"mini-key-value/store"
)

func TestApplySet(t *testing.T) {
	s := store.NewStore()
	cmd := store.Command{Op: "set", Key: "a", Value: "1"}

	err := s.Apply(cmd)
	if err != nil {
		t.Fatal("did not expect an error")
	}

	value, found := s.Get("a")
	if found == false || value != "1" {
		t.Fatal("expected a to be 1")
	}
}

func TestApplyDelete(t *testing.T) {
	s := store.NewStore()
	s.Set("a", "1")

	cmd := store.Command{Op: "delete", Key: "a"}
	s.Apply(cmd)

	_, found := s.Get("a")
	if found == true {
		t.Fatal("expected a to be deleted")
	}
}

func TestApplyUnknownOp(t *testing.T) {
	s := store.NewStore()
	cmd := store.Command{Op: "explode", Key: "a"}

	err := s.Apply(cmd)
	if err == nil {
		t.Fatal("expected an error for unknown op")
	}
}
