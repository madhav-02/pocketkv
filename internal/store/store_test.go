package store

import (
	"fmt"
	"testing"
)

func TestSetGetDel(t *testing.T) {
	s := New()
	if _, ok := s.Get("a"); ok {
		t.Fatal("found a key in an empty store")
	}

	s.Set("a", []byte("1"))
	s.Set("a", []byte("2"))
	if val, ok := s.Get("a"); !ok || string(val) != "2" {
		t.Fatalf("got %q, %v", val, ok)
	}

	if !s.Del("a") {
		t.Fatal("first delete should find the key")
	}
	if s.Del("a") {
		t.Fatal("second delete should not")
	}
}

func newWithClock(now *int64) *Store {
	s := New()
	s.now = func() int64 { return *now }
	return s
}

func TestExpire(t *testing.T) {
	now := int64(1000)
	s := newWithClock(&now)

	if s.ExpireAt("a", 2000) {
		t.Fatal("expired a key that isnt there")
	}

	s.Set("a", []byte("1"))
	if !s.ExpireAt("a", 2000) {
		t.Fatal("key should be there")
	}

	now = 1999
	if _, ok := s.Get("a"); !ok {
		t.Fatal("gone too early")
	}
	now = 2000
	if _, ok := s.Get("a"); ok {
		t.Fatal("should be expired")
	}
	if s.Len() != 0 {
		t.Fatal("expired key is still in memory after a read")
	}
}

func TestExpireInThePast(t *testing.T) {
	now := int64(1000)
	s := newWithClock(&now)

	for _, at := range []int64{1000, 999, 0, -5} {
		s.Set("a", []byte("1"))
		if !s.ExpireAt("a", at) {
			t.Fatalf("%d: key should be there", at)
		}
		if _, ok := s.Get("a"); ok {
			t.Fatalf("%d: key should be deleted", at)
		}
	}
}

func TestExpiredKeyLooksMissing(t *testing.T) {
	now := int64(1000)
	s := newWithClock(&now)
	expired := func() {
		now = 1000
		s.Set("a", []byte("1"))
		s.ExpireAt("a", 2000)
		now = 3000
	}

	expired()
	if s.Del("a") {
		t.Error("deleted an expired key")
	}
	expired()
	if s.ExpireAt("a", 9000) {
		t.Error("brought an expired key back")
	}
	expired()
	s.Get("a")
	s.Update("a", []byte("2"))
	if val, ok := s.Get("a"); !ok || string(val) != "2" {
		t.Errorf("update should make a fresh key, got %q, %v", val, ok)
	}
}

func TestSetClearsExpiryUpdateKeepsIt(t *testing.T) {
	now := int64(1000)
	s := newWithClock(&now)
	for _, key := range []string{"set", "update"} {
		s.Set(key, []byte("1"))
		s.ExpireAt(key, 2000)
	}
	s.Set("set", []byte("2"))
	s.Update("update", []byte("2"))

	now = 2000
	if _, ok := s.Get("set"); !ok {
		t.Error("set should clear the expiry")
	}
	if _, ok := s.Get("update"); ok {
		t.Error("update should keep the expiry")
	}
}

func TestDeleteExpired(t *testing.T) {
	now := int64(1000)
	s := newWithClock(&now)
	for i := range 100 {
		s.Set(fmt.Sprint("old", i), nil)
		s.ExpireAt(fmt.Sprint("old", i), 2000)
	}
	s.Set("later", nil)
	s.ExpireAt("later", 9000)
	s.Set("forever", nil)

	if n := s.DeleteExpired(1000); n != 0 {
		t.Fatalf("deleted %d keys too early", n)
	}

	now = 2000
	if n := s.DeleteExpired(10); n < 9 || n > 10 {
		t.Fatalf("looked at 10 keys but deleted %d", n)
	}
	s.DeleteExpired(1000)

	if s.Len() != 2 || len(s.expires) != 1 {
		t.Fatalf("%d keys and %d expiries left", s.Len(), len(s.expires))
	}
}

func TestNoLeftoverExpiry(t *testing.T) {
	now := int64(1000)
	s := newWithClock(&now)

	leave := map[string]func(){
		"set":     func() { s.Set("a", nil) },
		"del":     func() { s.Del("a") },
		"persist": func() { s.Persist("a") },
		"past":    func() { s.ExpireAt("a", 1) },
		"read":    func() { now = 5000; s.Get("a") },
	}
	for name, f := range leave {
		now = 1000
		s.Set("a", nil)
		s.ExpireAt("a", 2000)
		f()
		if len(s.expires) != 0 {
			t.Errorf("%s left an expiry behind", name)
		}
	}
}

func TestShrinkKeepsExpiries(t *testing.T) {
	now := int64(1000)
	s := newWithClock(&now)
	for i := range 5000 {
		s.Set(fmt.Sprint(i), nil)
		s.ExpireAt(fmt.Sprint(i), 2000)
	}
	s.Set("later", nil)
	s.ExpireAt("later", 9000)

	now = 2000
	s.DeleteExpired(10000)
	s.DeleteExpired(1)
	if s.peak != 1 {
		t.Fatalf("didnt shrink, peak is %d", s.peak)
	}
	if at, ok := s.ExpiresAt("later"); !ok || at != 9000 {
		t.Fatalf("lost the expiry, got %d, %v", at, ok)
	}
}

// INCR does a Get and then an Update, the key can expire right between them.
func TestExpiresBetweenGetAndUpdate(t *testing.T) {
	now := int64(1999)
	s := newWithClock(&now)
	s.Set("a", []byte("5"))
	s.ExpireAt("a", 2000)

	if _, ok := s.Get("a"); !ok {
		t.Fatal("gone too early")
	}
	now = 2000
	s.Update("a", []byte("6"))

	if val, ok := s.Get("a"); ok {
		t.Fatalf("lost its expiry, still have %q", val)
	}
}
