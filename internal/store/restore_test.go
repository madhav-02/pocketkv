package store

import "testing"

func TestRestoreIgnoresTheClock(t *testing.T) {
	now := int64(9000)
	s := newWithClock(&now)
	r := s.Restorer()

	// all of these times are already over
	r.Set("kept", []byte("1"), 2000)
	r.Persist("kept")
	r.Set("extended", []byte("2"), 0)
	r.ExpireAt("extended", 2000)
	r.ExpireAt("extended", 10000)
	r.Set("gone", []byte("3"), 2000)
	r.Set("replaced", []byte("4"), 2000)
	r.Set("replaced", []byte("5"), 0)
	r.Set("deleted", []byte("6"), 10000)
	r.Del("deleted")
	r.ExpireAt("deleted", 10000)

	for key, want := range map[string]string{"kept": "1", "extended": "2", "replaced": "5"} {
		if val, _ := s.Get(key); string(val) != want {
			t.Errorf("%s: got %q, want %q", key, val, want)
		}
	}
	for _, key := range []string{"gone", "deleted"} {
		if val, ok := s.Get(key); ok {
			t.Errorf("%s: should not be there, got %q", key, val)
		}
	}
	if at, _ := s.ExpiresAt("extended"); at != 10000 {
		t.Errorf("wrong expiry %d", at)
	}
	if len(s.expires) != 1 {
		t.Errorf("leftover expiries: %v", s.expires)
	}
}
