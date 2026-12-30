package server

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/madhav-02/pocketkv/internal/aof"
	"github.com/madhav-02/pocketkv/internal/store"
)

func startWithLog(t *testing.T) (s *Server, l *aof.Log, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "test.aof")
	l, err := aof.Open(path, aof.SyncNo)
	if err != nil {
		t.Fatal(err)
	}
	s, err = Listen("127.0.0.1:0", store.New(), l)
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	t.Cleanup(func() { s.Close() })
	return s, l, path
}

func TestWhatGetsLogged(t *testing.T) {
	const at = "4102444800000" // year 2100
	tests := []struct {
		name string
		cmds []string // sent one by one, replies ignored
		want string
	}{
		{"set", []string{cmd("SET", "a", "1")}, cmd("SET", "a", "1")},
		{"incr saves the result", []string{cmd("INCR", "a"), cmd("INCR", "a")},
			cmd("SET", "a", "1") + cmd("SET", "a", "2")},
		{"incr keeps the expiry", []string{cmd("SET", "a", "1"), cmd("PEXPIREAT", "a", at), cmd("DECR", "a")},
			cmd("SET", "a", "1") + cmd("PEXPIREAT", "a", at) + cmd("SET", "a", "0", "PXAT", at)},
		{"persist", []string{cmd("SET", "a", "1"), cmd("PEXPIREAT", "a", at), cmd("PERSIST", "a")},
			cmd("SET", "a", "1") + cmd("PEXPIREAT", "a", at) + cmd("PERSIST", "a")},
		{"past expiry is a del", []string{cmd("SET", "a", "1"), cmd("EXPIRE", "a", "-1")},
			cmd("SET", "a", "1") + cmd("DEL", "a")},
		{"del only what was there", []string{cmd("SET", "a", "1"), cmd("DEL", "x", "a", "a")},
			cmd("SET", "a", "1") + cmd("DEL", "a")},
		{"nothing changed", []string{cmd("GET", "a"), cmd("SET", "a", "1", "XX"), cmd("SET", "a"),
			cmd("EXPIRE", "a", "5"), cmd("PERSIST", "a"), cmd("DEL", "a"), cmd("PING")}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _, path := startWithLog(t)
			conn := dial(t, s.Addr().String())
			for _, c := range tt.cmds {
				if _, err := conn.Write([]byte(c)); err != nil {
					t.Fatal(err)
				}
				if _, err := conn.Read(make([]byte, 256)); err != nil {
					t.Fatal(err)
				}
			}
			// server is still running, a reply means its already in the file
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestLogFailureStopsServer(t *testing.T) {
	s, l, _ := startWithLog(t)
	conn := dial(t, s.Addr().String())
	check(t, conn, cmd("SET", "a", "1"), "+OK\r\n")

	l.Close() // next write will fail
	// PING before it was fine, only the SET should turn into an error
	check(t, conn, pingCmd+cmd("SET", "a", "2"), "+PONG\r\n-"+logFailed+"\r\n")
	check(t, conn, cmd("GET", "a"), "-"+logFailed+"\r\n")

	select {
	case <-s.Failed():
	case <-time.After(time.Second):
		t.Fatal("nobody was told about it")
	}
}

func TestManyClientsSyncAlways(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")
	l, err := aof.Open(path, aof.SyncAlways)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Listen("127.0.0.1:0", store.New(), l)
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	defer s.Close()

	var wg sync.WaitGroup
	for range 10 {
		conn := dial(t, s.Addr().String())
		wg.Go(func() {
			for range 10 {
				if _, err := conn.Write([]byte(cmd("INCR", "n"))); err != nil {
					t.Error(err)
					return
				}
				if _, err := conn.Read(make([]byte, 64)); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()

	want := ""
	for i := range 100 {
		want += cmd("SET", "n", strconv.Itoa(i+1))
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("log is missing something or out of order, %v\n%q", err, got)
	}
}

func TestRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")
	start := func() *Server {
		t.Helper()
		db := store.New()
		if _, _, err := aof.Load(path, db.Restorer()); err != nil {
			t.Fatal(err)
		}
		l, err := aof.Open(path, aof.SyncNo)
		if err != nil {
			t.Fatal(err)
		}
		s, err := Listen("127.0.0.1:0", db, l)
		if err != nil {
			t.Fatal(err)
		}
		go s.Serve()
		t.Cleanup(func() { s.Close() })
		return s
	}

	s := start()
	conn := dial(t, s.Addr().String())
	check(t, conn, cmd("SET", "a", "1")+cmd("SET", "b", "2")+cmd("DEL", "b"), "+OK\r\n+OK\r\n:1\r\n")
	check(t, conn, cmd("SET", "short", "x", "PX", "30")+cmd("SET", "long", "y", "EX", "100"), "+OK\r\n+OK\r\n")
	s.Close()
	size := fileSize(t, path)

	time.Sleep(50 * time.Millisecond) // short expires while the server is off
	s = start()
	if got := fileSize(t, path); got != size {
		t.Errorf("loading changed the log, %d bytes to %d", size, got)
	}
	conn = dial(t, s.Addr().String())
	check(t, conn, cmd("GET", "a")+cmd("GET", "b")+cmd("GET", "short")+cmd("TTL", "long"),
		"$1\r\n1\r\n$-1\r\n$-1\r\n:100\r\n")
	check(t, conn, cmd("INCR", "a"), ":2\r\n")
	s.Close()

	// new writes have to land after the old ones
	s = start()
	conn = dial(t, s.Addr().String())
	check(t, conn, cmd("GET", "a")+cmd("GET", "long"), "$1\r\n2\r\n$1\r\ny\r\n")
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}
