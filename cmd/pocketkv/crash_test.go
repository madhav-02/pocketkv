package main

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The test starts this same binary again, with this set it runs the real
// server and not the tests.
const runServer = "POCKETKV_TEST_SERVER"

func TestMain(m *testing.M) {
	if os.Getenv(runServer) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func startServer(t *testing.T, path, fsync string) (*exec.Cmd, string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-port", "0", "-aof", path, "-fsync", fsync)
	cmd.Env = append(os.Environ(), runServer+"=1")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})

	output := ""
	lines := bufio.NewScanner(stderr)
	for lines.Scan() {
		if _, addr, ok := strings.Cut(lines.Text(), "listening on "); ok {
			go io.Copy(io.Discard, stderr)
			return cmd, addr
		}
		output += lines.Text() + "\n"
	}
	t.Fatalf("server didnt start:\n%s", output)
	return nil, ""
}

// writer has its own keys and remembers what the server said yes to.
type writer struct {
	id    int
	count int // last INCR reply
	keys  int // keys 1 to this one got an OK
}

// run writes until the server is gone.
func (w *writer) run(addr string) error {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	r := bufio.NewReader(conn)

	for {
		next := w.keys + 1
		fmt.Fprint(conn, command("INCR", w.counter()), command("SET", w.key(next), fmt.Sprint(next)))

		line, err := r.ReadString('\n')
		if err != nil {
			return nil
		}
		if want := fmt.Sprintf(":%d\r\n", w.count+1); line != want {
			return fmt.Errorf("INCR: got %q, want %q", line, want)
		}
		w.count++

		line, err = r.ReadString('\n')
		if err != nil {
			return nil
		}
		if line != "+OK\r\n" {
			return fmt.Errorf("SET: got %q", line)
		}
		w.keys = next
	}
}

// check looks for everything that was confirmed. One more INCR is fine too,
// it was saved but the server died before the reply got out.
func (w *writer) check(addr string) error {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	r := bufio.NewReader(conn)

	got := 0
	if w.count > 0 {
		if got, err = getInt(conn, r, w.counter()); err != nil {
			return err
		}
		if got != w.count && got != w.count+1 {
			return fmt.Errorf("writer %d: counter is %d, last reply was %d", w.id, got, w.count)
		}
		w.count = got
	}
	for n := 1; n <= w.keys; n++ {
		if got, err = getInt(conn, r, w.key(n)); err != nil {
			return err
		}
		if got != n {
			return fmt.Errorf("%s: got %d", w.key(n), got)
		}
	}
	return nil
}

func (w *writer) counter() string  { return fmt.Sprintf("count:%d", w.id) }
func (w *writer) key(n int) string { return fmt.Sprintf("key:%d:%d", w.id, n) }

func getInt(conn net.Conn, r *bufio.Reader, key string) (n int, err error) {
	fmt.Fprint(conn, command("GET", key))
	size := 0
	if _, err := fmt.Fscanf(r, "$%d\r\n", &size); err != nil {
		return 0, fmt.Errorf("GET %s: %w", key, err)
	}
	if size < 0 {
		return 0, fmt.Errorf("%s is lost", key)
	}
	_, err = fmt.Fscanf(r, "%d\r\n", &n)
	return n, err
}

func command(args ...string) string {
	s := fmt.Sprintf("*%d\r\n", len(args))
	for _, a := range args {
		s += fmt.Sprintf("$%d\r\n%s\r\n", len(a), a)
	}
	return s
}

// Killing the process is not the same as a power cut. What the OS already
// has still gets to the disk, so here all modes should keep everything.
func TestKill(t *testing.T) {
	for _, fsync := range []string{"always", "everysec", "no"} {
		t.Run(fsync, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "test.aof")
			writers := make([]*writer, 8)
			for i := range writers {
				writers[i] = &writer{id: i}
			}

			cmd, addr := startServer(t, path, fsync)
			for round := range 5 {
				before := total(writers)
				server := cmd.Process
				time.AfterFunc(time.Duration(20+rand.IntN(100))*time.Millisecond, func() {
					server.Kill()
				})
				each(t, writers, func(w *writer) error { return w.run(addr) })
				cmd.Wait()
				if got := cmd.ProcessState.String(); got != "signal: killed" {
					t.Fatal("server stopped on its own: ", got)
				}
				if total(writers) == before {
					t.Fatal("nothing was written before the kill")
				}

				cmd, addr = startServer(t, path, fsync)
				each(t, writers, func(w *writer) error { return w.check(addr) })
				if t.Failed() {
					t.Fatalf("after kill %d", round+1)
				}
			}
			t.Logf("%d confirmed keys, 5 kills", total(writers))
		})
	}
}

func each(t *testing.T, writers []*writer, f func(*writer) error) {
	t.Helper()
	var wg sync.WaitGroup
	for _, w := range writers {
		wg.Go(func() {
			if err := f(w); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

func total(writers []*writer) int {
	n := 0
	for _, w := range writers {
		n += w.keys
	}
	return n
}
