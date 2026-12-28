package store

import "time"

type entry struct {
	val       []byte
	expiresAt int64 // unix ms, 0 means never
}

// Store is not safe for many goroutines, the server only uses it from one.
type Store struct {
	data map[string]entry
	now  func() int64 // tests replace this so they dont have to sleep
}

func New() *Store {
	return &Store{
		data: make(map[string]entry),
		now:  func() int64 { return time.Now().UnixMilli() },
	}
}

func (s *Store) Get(key string) ([]byte, bool) {
	e, ok := s.lookup(key)
	return e.val, ok
}

// Set also removes any expiry the key had, same as redis. It keeps val as
// it is, dont change it afterwards.
func (s *Store) Set(key string, val []byte) {
	s.data[key] = entry{val: val}
}

// Update is like Set but the expiry stays.
func (s *Store) Update(key string, val []byte) {
	e, _ := s.lookup(key)
	e.val = val
	s.data[key] = e
}

func (s *Store) Del(key string) bool {
	_, ok := s.lookup(key)
	delete(s.data, key)
	return ok
}

// ExpireAt takes unix time in ms. A time in the past deletes the key now.
func (s *Store) ExpireAt(key string, at int64) bool {
	e, ok := s.lookup(key)
	if !ok {
		return false
	}
	if at <= s.now() {
		delete(s.data, key)
		return true
	}
	e.expiresAt = at
	s.data[key] = e
	return true
}

// Len can include expired keys that nobody touched yet.
func (s *Store) Len() int {
	return len(s.data)
}

// All reads go through here, so an expired key is never seen by anyone.
func (s *Store) lookup(key string) (entry, bool) {
	e, ok := s.data[key]
	if ok && e.expiresAt != 0 && e.expiresAt <= s.now() {
		delete(s.data, key)
		return entry{}, false
	}
	return e, ok
}
