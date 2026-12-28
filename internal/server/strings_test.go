package server

import "testing"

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
