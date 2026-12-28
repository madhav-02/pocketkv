package store

import "testing"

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
