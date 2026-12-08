package store

// GetAll returns a COPY of every key and value.
// Raft's Snapshot needs a picture of the whole store at one moment.
func (s *Store) GetAll() map[string]string {
	result := make(map[string]string)

	s.mu.Lock()
	for key, value := range s.data {
		result[key] = value
	}
	s.mu.Unlock()

	return result
}

// ReplaceAll throws away everything in the store and loads the given data.
// Raft's Restore uses this to load a snapshot.
func (s *Store) ReplaceAll(data map[string]string) {
	s.mu.Lock()
	s.data = data
	s.mu.Unlock()
}
