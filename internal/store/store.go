package store

// Store is not safe for many goroutines, the server only uses it from one.
type Store struct {
	data map[string][]byte
}

func New() *Store {
	return &Store{data: make(map[string][]byte)}
}

func (s *Store) Get(key string) ([]byte, bool) {
	val, ok := s.data[key]
	return val, ok
}

// Set keeps val as it is, dont change it afterwards.
func (s *Store) Set(key string, val []byte) {
	s.data[key] = val
}

func (s *Store) Del(key string) bool {
	_, ok := s.data[key]
	delete(s.data, key)
	return ok
}

func (s *Store) Len() int {
	return len(s.data)
}
