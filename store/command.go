package store

import "errors"

// Command describes one operation as plain data.
// Op is "set" or "delete".
type Command struct {
	Op    string `json:"op"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Apply runs a command on the store.
func (s *Store) Apply(cmd Command) error {
	if cmd.Op == "set" {
		s.Set(cmd.Key, cmd.Value)
		return nil
	}
	if cmd.Op == "delete" {
		s.Delete(cmd.Key)
		return nil
	}
	return errors.New("unknown op: " + cmd.Op)
}
