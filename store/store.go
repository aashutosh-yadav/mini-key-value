package store

import "sync"

// Store keeps all our keys and values in a map.
type Store struct {
	mu   sync.Mutex
	data map[string]string
}

// NewStore makes an empty store.
func NewStore() *Store {
	s := Store{}
	s.data = make(map[string]string)
	return &s
}

// Set saves a value for a key.
func (s *Store) Set(key string, value string) {
	s.mu.Lock()
	s.data[key] = value
	s.mu.Unlock()
}

// Get returns the value for a key.
// found is false if the key does not exist.
func (s *Store) Get(key string) (string, bool) {
	s.mu.Lock()
	value, found := s.data[key]
	s.mu.Unlock()
	return value, found
}

// Delete removes a key.
func (s *Store) Delete(key string) {
	s.mu.Lock()
	delete(s.data, key)
	s.mu.Unlock()
}
