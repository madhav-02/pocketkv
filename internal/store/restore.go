package store

type restorer struct{ s *Store }

// Restorer puts old changes back, in the order they happened. It never looks
// at the clock. A key can have an expiry that is over by now and a PERSIST
// right after it, dropping it too early would lose the key.
func (s *Store) Restorer() Journal {
	return restorer{s}
}

func (r restorer) Set(key string, val []byte, at int64) {
	r.s.data[key] = val
	delete(r.s.expires, key)
	if at != 0 {
		r.s.setExpiry(key, at)
	}
}

func (r restorer) Del(key string) {
	r.s.remove(key)
}

func (r restorer) ExpireAt(key string, at int64) {
	if _, ok := r.s.data[key]; ok {
		r.s.setExpiry(key, at)
	}
}

func (r restorer) Persist(key string) {
	delete(r.s.expires, key)
}
