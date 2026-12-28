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

func TestEchoManyClients(t *testing.T) {
	addr := startServer(t)

	// first one stays idle, it shouldnt block the second
	idle := dial(t, addr)
	busy := dial(t, addr)

	for _, conn := range []net.Conn{busy, idle} {
		if _, err := conn.Write([]byte("hello")); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 5)
		if _, err := io.ReadFull(conn, buf); err != nil {
			t.Fatal(err)
		}
		if string(buf) != "hello" {
			t.Fatalf("got %q", buf)
		}
	}
}
