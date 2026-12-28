package server

import (
	"io"
	"net"
	"testing"
	"time"
)

func startServer(t *testing.T) string {
	t.Helper()
	s, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	t.Cleanup(func() { s.Close() })
	return s.Addr().String()
}

func dial(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	t.Cleanup(func() { conn.Close() })
	return conn
}

func check(t *testing.T, conn net.Conn, in, want string) {
	t.Helper()
	if _, err := io.WriteString(conn, in); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(want))
	if n, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("%q: got %q, %v", in, buf[:n], err)
	}
	if string(buf) != want {
		t.Fatalf("%q: got %q, want %q", in, buf, want)
	}
}

const ping = "*1\r\n$4\r\nPING\r\n"

func TestManyClients(t *testing.T) {
	addr := startServer(t)

	// first one stays idle, it shouldnt block the second
	idle := dial(t, addr)
	busy := dial(t, addr)
	check(t, busy, ping, "+PONG\r\n")
	check(t, idle, ping, "+PONG\r\n")
}

func TestBasicCommands(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, "*2\r\n$4\r\nping\r\n$2\r\nhi\r\n", "$2\r\nhi\r\n")
	check(t, conn, "*2\r\n$4\r\nEcho\r\n$2\r\nhi\r\n", "$2\r\nhi\r\n")
	check(t, conn, "*1\r\n$4\r\nECHO\r\n", "-ERR wrong number of arguments for 'echo' command\r\n")
	check(t, conn, "*1\r\n$4\r\nNOPE\r\n", "-ERR unknown command 'nope'\r\n")
	check(t, conn, "*0\r\n"+ping, "+PONG\r\n")
}

func TestPipeline(t *testing.T) {
	conn := dial(t, startServer(t))

	// the half command at the end should not hold back the first two replies
	check(t, conn, ping+ping+"*1\r\n$4\r\nPI", "+PONG\r\n+PONG\r\n")
	check(t, conn, "NG\r\n", "+PONG\r\n")
}

func TestBadProtocolCloses(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, "hello\r\n", "-ERR Protocol error: expected '*', got 'h'\r\n")
	if _, err := conn.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("got %v, want EOF", err)
	}
}

func TestCloseWithOpenClients(t *testing.T) {
	s, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()

	conn := dial(t, s.Addr().String())
	check(t, conn, ping, "+PONG\r\n")

	done := make(chan error, 1)
	go func() { done <- s.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("close is stuck")
	}

	if _, err := conn.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("got %v, want EOF", err)
	}
	if c, err := net.Dial("tcp", s.Addr().String()); err == nil {
		c.Close()
		t.Fatal("still accepting clients")
	}
}
