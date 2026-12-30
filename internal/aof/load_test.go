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

func openAndClose(path string, to Target) (Loaded, error) {
	l, loaded, err := Open(path, SyncNo, to)
	if err != nil {
		return loaded, err
	}
	return loaded, l.Close()
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")
	l, loaded, err := Open(path, SyncNo, &recorder{})
	if err != nil || loaded != (Loaded{}) {
		t.Fatalf("no file should be ok, got %v, %v", loaded, err)
	}
	l.Set("a", []byte("x\r\n\x00y"), 0)
	l.Set("b", nil, 5000)
	l.ExpireAt("a", 6000)
	l.Persist("a")
	l.Del("a")
	if err := errors.Join(l.Flush(), l.Close()); err != nil {
		t.Fatal(err)
	}

	r := &recorder{}
	loaded, err = openAndClose(path, r)
	want := []string{`set a "x\r\n\x00y" 0`, `set b "" 5000`, "expire a 6000", "persist a", "del a"}
	if err != nil || loaded.Records != len(want) || !slices.Equal(r.got, want) {
		t.Errorf("got %v, %v, %v", loaded, err, r.got)
	}
}

func TestOnlyOneServerPerLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")
	l, _, err := Open(path, SyncNo, discard{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	// half a record, like the first server is in the middle of a write
	const half = "*2\r\n$3\r\nDE"
	if err := os.WriteFile(path, []byte(half), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openAndClose(path, discard{}); err == nil {
		t.Fatal("second one should not be able to open it")
	}
	if got, _ := os.ReadFile(path); string(got) != half {
		t.Errorf("second one changed the file to %q", got)
	}

	l.Close()
	if _, err := openAndClose(path, discard{}); err != nil {
		t.Errorf("nobody uses it anymore, got %v", err)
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
			_, err := openAndClose(path, r)
			if err == nil || !strings.Contains(err.Error(), "record 2") {
				t.Errorf("should say which record is bad, got %v", err)
			}
			if !slices.Equal(r.got, []string{"del a"}) {
				t.Errorf("got %v", r.got)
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

		l, loaded, err := Open(path, SyncNo, discard{})
		if err != nil || loaded != (Loaded{want, int64(size - good)}) {
			t.Fatalf("%d bytes: got %v, %v, want %d, %d", size, loaded, err, want, size-good)
		}

		// the next write has to start clean
		l.Persist("z")
		if err := errors.Join(l.Flush(), l.Close()); err != nil {
			t.Fatal(err)
		}
		r := &recorder{}
		loaded, err = openAndClose(path, r)
		if err != nil || loaded != (Loaded{Records: want + 1}) || r.got[want] != "persist z" {
			t.Fatalf("%d bytes, after a write: got %v, %v, %v", size, loaded, err, r.got)
		}
	}
}

// Somebody can give the wrong file by mistake, dont wipe it.
func TestLoadNotALog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("buy milk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openAndClose(path, discard{}); err == nil {
		t.Error("should be an error")
	}
	if got, _ := os.ReadFile(path); string(got) != "buy milk" {
		t.Errorf("file was changed to %q", got)
	}
}

func TestLoadBiggestValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")
	l, _, err := Open(path, SyncNo, discard{})
	if err != nil {
		t.Fatal(err)
	}
	// biggest one a client can send with SET k v EX 1
	size := resp.MaxCommand - len("SETkEX1")
	l.Set("k", make([]byte, size), 4102444800000)
	if err := errors.Join(l.Flush(), l.Close()); err != nil {
		t.Fatal(err)
	}
	if loaded, err := openAndClose(path, discard{}); loaded.Records != 1 || err != nil {
		t.Errorf("got %v, %v", loaded, err)
	}
}

type discard struct{}

func (discard) Set(string, []byte, int64) {}
func (discard) Del(string)                {}
func (discard) ExpireAt(string, int64)    {}
func (discard) Persist(string)            {}
