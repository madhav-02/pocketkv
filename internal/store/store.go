package store

import (
	"maps"
	"time"
)

// Store is not safe for many goroutines, the server only uses it from one.
type Store struct {
	data    map[string][]byte
	expires map[string]int64 // unix ms, only keys that have an expiry
	peak    int              // biggest expires has been since the last shrink
	now     func() int64     // tests replace this so they dont have to sleep
}

func New() *Store {
	return &Store{
		data:    make(map[string][]byte),
		expires: make(map[string]int64),
		now:     func() int64 { return time.Now().UnixMilli() },
	}
}

// All reads go through here, so an expired key is never seen by anyone.
func (s *Store) Get(key string) ([]byte, bool) {
	if at, ok := s.expires[key]; ok && at <= s.now() {
		s.remove(key)
		return nil, false
	}
	val, ok := s.data[key]
	return val, ok
}

// Set also removes any expiry the key had, same as redis. It keeps val as
// it is, dont change it afterwards.
func (s *Store) Set(key string, val []byte) {
	s.data[key] = val
	delete(s.expires, key)
}

// Update is like Set but the expiry stays. Call Get first. It doesnt check
// the time again on purpose, if the key expired since that Get we would drop
// the expiry and the new value would live forever.
func (s *Store) Update(key string, val []byte) {
	s.data[key] = val
}

func (s *Store) Del(key string) bool {
	_, ok := s.Get(key)
	s.remove(key)
	return ok
}

// ExpireAt takes unix time in ms. A time in the past deletes the key now.
func (s *Store) ExpireAt(key string, at int64) bool {
	if _, ok := s.Get(key); !ok {
		return false
	}
	if at <= s.now() {
		s.remove(key)
		return true
	}
	s.expires[key] = at
	s.peak = max(s.peak, len(s.expires))
	return true
}

// ExpiresAt returns 0 if the key never expires.
func (s *Store) ExpiresAt(key string) (int64, bool) {
	_, ok := s.Get(key)
	return s.expires[key], ok
}

// Persist returns false if there was no expiry to remove.
func (s *Store) Persist(key string) bool {
	if at, ok := s.ExpiresAt(key); !ok || at == 0 {
		return false
	}
	delete(s.expires, key)
	return true
}

// DeleteExpired looks at up to n keys that have an expiry and returns how
// many it deleted. Go starts a map loop at a random place, so calling this
// again looks at different keys.
func (s *Store) DeleteExpired(n int) int {
	s.shrink()
	now := s.now()
	deleted := 0
	for key, at := range s.expires {
		if n == 0 {
			break
		}
		n--
		if at <= now {
			s.remove(key)
			deleted++
		}
	}
	return deleted
}

// Go maps never get smaller. After a million keys expire, looping over the
// few that are left still walks all the empty space, so copy them out.
func (s *Store) shrink() {
	if s.peak < 1000 || len(s.expires) > s.peak/100 {
		return
	}
	small := make(map[string]int64, len(s.expires))
	maps.Copy(small, s.expires)
	s.expires = small
	s.peak = len(small)
}

func (s *Store) Now() int64 {
	return s.now()
}

// Len can include expired keys that are not cleaned up yet.
func (s *Store) Len() int {
	return len(s.data)
}

func (s *Store) remove(key string) {
	delete(s.data, key)
	delete(s.expires, key)
}
