package server

import (
	"errors"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/madhav-02/pocketkv/internal/aof"
	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
)

func TestPipelineIsOneRequest(t *testing.T) {
	s := &Server{requests: make(chan request)}
	client, conn := net.Pipe()
	defer client.Close()
	go s.handle(conn)

	go client.Write([]byte(strings.Repeat(pingCmd, 10)))
	req := <-s.requests
	if len(req.cmds) != 10 {
		t.Errorf("got %d commands in one request, want 10", len(req.cmds))
	}
	req.done <- len(req.cmds)
}

func TestLongPipeline(t *testing.T) {
	conn := dial(t, startServer(t))
	var in, want strings.Builder
	for i := range 5000 {
		n := strconv.Itoa(i)
		in.WriteString(cmd("SET", "a", n) + cmd("GET", "a") + cmd("INCR", "n"))
		want.WriteString("+OK\r\n$" + strconv.Itoa(len(n)) + "\r\n" + n + "\r\n:" + strconv.Itoa(i+1) + "\r\n")
	}
	check(t, conn, in.String(), want.String())
}

func TestPipelineOfBigReplies(t *testing.T) {
	conn := dial(t, startServer(t))
	val := strings.Repeat("x", flushAt)
	check(t, conn, cmd("SET", "a", val), "+OK\r\n")

	reply := "$" + strconv.Itoa(len(val)) + "\r\n" + val + "\r\n"
	check(t, conn, strings.Repeat(cmd("GET", "a")+pingCmd, 50), strings.Repeat(reply+"+PONG\r\n", 50))
}

func TestGoodCommandsBeforeBadOne(t *testing.T) {
	conn := dial(t, startServer(t))
	check(t, conn, pingCmd+cmd("SET", "a", "1")+cmd("GET", "a")+"junk\r\n",
		"+PONG\r\n+OK\r\n$1\r\n1\r\n-ERR Protocol error: expected '*', got 'j'\r\n")
}

func TestRequestStopsWhenReplyIsBig(t *testing.T) {
	db := store.New()
	db.Set("a", make([]byte, flushAt/2))
	get := [][]byte{[]byte("GET"), []byte("a")}
	r := request{cmds: [][][]byte{get, get, get, get}, w: resp.NewWriter(nil)}
	if r.run(db); r.ran != 2 {
		t.Errorf("ran %d, should stop after 2", r.ran)
	}
}

// Replies that wait to be sent are from before the failure, keep them.
func TestLogFailureKeepsOldReplies(t *testing.T) {
	db := store.New()
	l, _, err := aof.Open(filepath.Join(t.TempDir(), "test.aof"), aof.SyncNo, db.Restorer())
	if err != nil {
		t.Fatal(err)
	}
	db.SetJournal(l)
	l.Close()
	s := &Server{log: l}

	set := [][]byte{[]byte("SET"), []byte("a"), []byte("1")}
	for _, when := range []string{"while writing", "already failed"} {
		var out strings.Builder
		w := resp.NewWriter(&out)
		w.Simple("OLD")
		done := make(chan int, 1)
		err := s.runBatch(db, []request{{cmds: [][][]byte{set, set}, w: w, done: done}})
		w.Flush()
		want := "+OLD\r\n" + strings.Repeat("-"+logFailed+"\r\n", 2)
		if err == nil || out.String() != want || <-done != 2 {
			t.Errorf("%s: got %v, %q", when, errors.Unwrap(err), out.String())
		}
	}
}
