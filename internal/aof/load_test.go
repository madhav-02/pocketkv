package aof

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/madhav-02/pocketkv/internal/resp"
)

type recorder struct{ got []string }

func (r *recorder) add(format string, args ...any) {
	r.got = append(r.got, fmt.Sprintf(format, args...))
}

func (r *recorder) Set(key string, val []byte, at int64) { r.add("set %s %q %d", key, val, at) }
func (r *recorder) Del(key string)                       { r.add("del %s", key) }
func (r *recorder) ExpireAt(key string, at int64)        { r.add("expire %s %d", key, at) }
func (r *recorder) Persist(key string)                   { r.add("persist %s", key) }

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")
	if n, _, err := Load(path, &recorder{}); n != 0 || err != nil {
		t.Fatalf("no file should be ok, got %d, %v", n, err)
	}

	l, err := Open(path, SyncNo)
	if err != nil {
		t.Fatal(err)
	}
	if n, _, err := Load(path, &recorder{}); n != 0 || err != nil {
		t.Fatalf("empty file should be ok, got %d, %v", n, err)
	}
	l.Set("a", []byte("x\r\n\x00y"), 0)
	l.Set("b", nil, 5000)
	l.ExpireAt("a", 6000)
	l.Persist("a")
	l.Del("a")
	if err := l.Flush(); err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	r := &recorder{}
	n, _, err := Load(path, r)
	want := []string{`set a "x\r\n\x00y" 0`, `set b "" 5000`, "expire a 6000", "persist a", "del a"}
	if err != nil || n != len(want) || !slices.Equal(r.got, want) {
		t.Errorf("got %d, %v, %v", n, err, r.got)
	}
}

func TestLoadBadRecords(t *testing.T) {
	const good = "*2\r\n$3\r\nDEL\r\n$1\r\na\r\n"
	tests := map[string]string{
		"garbage":        "hello\r\n",
		"damaged length": "*2\r\n$3\r\nDEL\r\n$1000\r\na\r\n",
		"too long":       "*2\r\n$3\r\nDEL\r\n$1\r\nabc\r\n",
		"empty command":  "*0\r\n",
		"no key":         "*1\r\n$3\r\nDEL\r\n",
		"unknown":        "*2\r\n$4\r\nINCR\r\n$1\r\na\r\n",
		"set options":    "*4\r\n$3\r\nSET\r\n$1\r\na\r\n$1\r\n1\r\n$2\r\nNX\r\n",
		"bad time":       "*3\r\n$9\r\nPEXPIREAT\r\n$1\r\na\r\n$3\r\nabc\r\n",
		"zero time":      "*5\r\n$3\r\nSET\r\n$1\r\na\r\n$1\r\n1\r\n$4\r\nPXAT\r\n$1\r\n0\r\n",
	}
	for name, bad := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test.aof")
			if err := os.WriteFile(path, []byte(good+bad+good), 0o600); err != nil {
				t.Fatal(err)
			}
			r := &recorder{}
			n, _, err := Load(path, r)
			if err == nil || !strings.Contains(err.Error(), "record 2") {
				t.Errorf("should say which record is bad, got %v", err)
			}
			if n != 1 || !slices.Equal(r.got, []string{"del a"}) {
				t.Errorf("got %d, %v", n, r.got)
			}
			if got, _ := os.ReadFile(path); string(got) != good+bad+good {
				t.Errorf("file was changed to %q", got)
			}
		})
	}
}

func TestLoadCutOff(t *testing.T) {
	records := []string{
		"*3\r\n$3\r\nSET\r\n$1\r\na\r\n$12\r\nx\r\n*1\r\nhello\r\n",
		"*5\r\n$3\r\nSET\r\n$1\r\nb\r\n$0\r\n\r\n$4\r\nPXAT\r\n$4\r\n5000\r\n",
		"*2\r\n$3\r\nDEL\r\n$1\r\na\r\n",
	}
	all := strings.Join(records, "")
	path := filepath.Join(t.TempDir(), "test.aof")

	for size := range len(all) + 1 {
		if err := os.WriteFile(path, []byte(all[:size]), 0o600); err != nil {
			t.Fatal(err)
		}
		want, good := 0, 0
		for _, rec := range records {
			if good+len(rec) > size {
				break
			}
			good += len(rec)
			want++
		}

		n, cut, err := Load(path, discard{})
		if err != nil || n != want || cut != int64(size-good) {
			t.Fatalf("%d bytes: got %d, %d, %v, want %d, %d", size, n, cut, err, want, size-good)
		}

		// the next write has to start clean
		l, err := Open(path, SyncNo)
		if err != nil {
			t.Fatal(err)
		}
		l.Persist("z")
		if err := errors.Join(l.Flush(), l.Close()); err != nil {
			t.Fatal(err)
		}
		r := &recorder{}
		n, cut, err = Load(path, r)
		if err != nil || n != want+1 || cut != 0 || r.got[n-1] != "persist z" {
			t.Fatalf("%d bytes, after a write: got %d, %d, %v, %v", size, n, cut, err, r.got)
		}
	}
}

// Somebody can give the wrong file by mistake, dont wipe it.
func TestLoadNotALog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("buy milk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(path, discard{}); err == nil {
		t.Error("should be an error")
	}
	if got, _ := os.ReadFile(path); string(got) != "buy milk" {
		t.Errorf("file was changed to %q", got)
	}
}

func TestLoadBiggestValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")
	l, err := Open(path, SyncNo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// biggest one a client can send with SET k v EX 1
	size := resp.MaxCommand - len("SETkEX1")
	l.Set("k", make([]byte, size), 4102444800000)
	if err := l.Flush(); err != nil {
		t.Fatal(err)
	}
	if n, _, err := Load(path, discard{}); n != 1 || err != nil {
		t.Errorf("got %d, %v", n, err)
	}
}

type discard struct{}

func (discard) Set(string, []byte, int64) {}
func (discard) Del(string)                {}
func (discard) ExpireAt(string, int64)    {}
func (discard) Persist(string)            {}
