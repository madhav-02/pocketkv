package server

import (
	"io"
	"sync"
	"testing"
)

func TestSetGetDel(t *testing.T) {
	addr := startServer(t)
	a := dial(t, addr)
	b := dial(t, addr)

	check(t, a, cmd("GET", "name"), "$-1\r\n")
	check(t, a, cmd("SET", "name", "bob"), "+OK\r\n")
	check(t, b, cmd("GET", "name"), "$3\r\nbob\r\n")
	check(t, b, cmd("SET", "name", ""), "+OK\r\n")
	check(t, a, cmd("GET", "name"), "$0\r\n\r\n")
	check(t, a, cmd("SET", "x", "\x00\r\n"), "+OK\r\n")
	check(t, a, cmd("GET", "x"), "$3\r\n\x00\r\n\r\n")
	check(t, a, cmd("DEL", "name", "x", "x", "nope"), ":2\r\n")
	check(t, a, cmd("GET", "name"), "$-1\r\n")
	check(t, a, cmd("SET", "name"), "-ERR wrong number of arguments for 'set' command\r\n")
}

func TestIncr(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("INCR", "n"), ":1\r\n")
	check(t, conn, cmd("INCR", "n"), ":2\r\n")
	check(t, conn, cmd("GET", "n"), "$1\r\n2\r\n")
	check(t, conn, cmd("DBSIZE"), ":1\r\n")

	for _, bad := range []string{"abc", "", "+5", "007", " 1", "1.5", "9223372036854775808"} {
		check(t, conn, cmd("SET", "n", bad), "+OK\r\n")
		check(t, conn, cmd("INCR", "n"), "-ERR value is not an integer or out of range\r\n")
	}

	check(t, conn, cmd("SET", "n", "9223372036854775807"), "+OK\r\n")
	check(t, conn, cmd("INCR", "n"), "-ERR increment or decrement would overflow\r\n")
	check(t, conn, cmd("GET", "n"), "$19\r\n9223372036854775807\r\n")
}

func TestIncrFromManyClients(t *testing.T) {
	addr := startServer(t)

	var wg sync.WaitGroup
	for range 20 {
		conn := dial(t, addr)
		wg.Go(func() {
			buf := make([]byte, 64)
			for range 100 {
				if _, err := io.WriteString(conn, cmd("INCR", "n")); err != nil {
					t.Error(err)
					return
				}
				if _, err := conn.Read(buf); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()

	check(t, dial(t, addr), cmd("GET", "n"), "$4\r\n2000\r\n")
}

func TestDecr(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("DECR", "n"), ":-1\r\n")
	check(t, conn, cmd("SET", "n", "10"), "+OK\r\n")
	check(t, conn, cmd("DECR", "n"), ":9\r\n")
	check(t, conn, cmd("SET", "n", "-9223372036854775808"), "+OK\r\n")
	check(t, conn, cmd("DECR", "n"), "-ERR increment or decrement would overflow\r\n")
}

func TestExists(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("EXISTS", "a"), ":0\r\n")
	check(t, conn, cmd("SET", "a", ""), "+OK\r\n")
	check(t, conn, cmd("EXISTS", "a", "a", "nope"), ":2\r\n")
	check(t, conn, cmd("GET", "a"), "$0\r\n\r\n")
	check(t, conn, cmd("EXISTS"), "-ERR wrong number of arguments for 'exists' command\r\n")
}
