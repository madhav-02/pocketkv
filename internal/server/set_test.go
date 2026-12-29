package server

import (
	"testing"
	"time"
)

func TestSetNXAndXX(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("SET", "a", "1", "XX"), "$-1\r\n")
	check(t, conn, cmd("GET", "a"), "$-1\r\n")
	check(t, conn, cmd("SET", "a", "1", "NX"), "+OK\r\n")
	check(t, conn, cmd("SET", "a", "2", "nx"), "$-1\r\n")
	check(t, conn, cmd("GET", "a"), "$1\r\n1\r\n")
	check(t, conn, cmd("SET", "a", "3", "xx"), "+OK\r\n")
	check(t, conn, cmd("GET", "a"), "$1\r\n3\r\n")
}

func TestSetWithExpiry(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("SET", "a", "1", "EX", "100"), "+OK\r\n")
	check(t, conn, cmd("TTL", "a"), ":100\r\n")

	// a SET that did nothing should leave the old expiry alone
	check(t, conn, cmd("SET", "a", "2", "NX", "EX", "5"), "$-1\r\n")
	check(t, conn, cmd("TTL", "a"), ":100\r\n")

	check(t, conn, cmd("SET", "a", "2", "px", "50", "XX"), "+OK\r\n")
	time.Sleep(100 * time.Millisecond)
	check(t, conn, cmd("SET", "a", "3", "NX"), "+OK\r\n")
	check(t, conn, cmd("TTL", "a"), ":-1\r\n")
}

func TestSetBadOptions(t *testing.T) {
	conn := dial(t, startServer(t))

	const (
		syntax  = "-ERR syntax error\r\n"
		badInt  = "-ERR value is not an integer or out of range\r\n"
		badTime = "-ERR invalid expire time in 'set' command\r\n"
	)
	tests := []struct {
		opts []string
		want string
	}{
		{[]string{"what"}, syntax},
		{[]string{"NX", "XX"}, syntax},
		{[]string{"EX"}, syntax},
		{[]string{"EX", "1", "PX", "1"}, syntax},
		{[]string{"EX", "abc"}, badInt},
		{[]string{"EX", "0"}, badTime},
		{[]string{"PX", "-1"}, badTime},
		{[]string{"EX", "9223372036854775807"}, badTime},
	}
	for _, tt := range tests {
		check(t, conn, cmd(append([]string{"SET", "a", "1"}, tt.opts...)...), tt.want)
	}
	check(t, conn, cmd("GET", "a"), "$-1\r\n")
}
