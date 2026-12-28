package server

import (
	"strconv"
	"testing"
	"time"
)

func TestExpireAndTTL(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("TTL", "a"), ":-2\r\n")
	check(t, conn, cmd("EXPIRE", "a", "100"), ":0\r\n")

	check(t, conn, cmd("SET", "a", "1"), "+OK\r\n")
	check(t, conn, cmd("TTL", "a"), ":-1\r\n")
	check(t, conn, cmd("EXPIRE", "a", "100"), ":1\r\n")
	check(t, conn, cmd("TTL", "a"), ":100\r\n")

	// counters keep the expiry, a plain SET drops it
	check(t, conn, cmd("INCR", "a"), ":2\r\n")
	check(t, conn, cmd("TTL", "a"), ":100\r\n")
	check(t, conn, cmd("SET", "a", "1"), "+OK\r\n")
	check(t, conn, cmd("TTL", "a"), ":-1\r\n")
}

func TestPersist(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("PERSIST", "a"), ":0\r\n")
	check(t, conn, cmd("SET", "a", "1"), "+OK\r\n")
	check(t, conn, cmd("PERSIST", "a"), ":0\r\n")
	check(t, conn, cmd("EXPIRE", "a", "100"), ":1\r\n")
	check(t, conn, cmd("PERSIST", "a"), ":1\r\n")
	check(t, conn, cmd("TTL", "a"), ":-1\r\n")
}

func TestKeyGoesAway(t *testing.T) {
	conn := dial(t, startServer(t))

	at := time.Now().Add(150 * time.Millisecond).UnixMilli()
	check(t, conn, cmd("SET", "a", "1"), "+OK\r\n")
	check(t, conn, cmd("PEXPIREAT", "a", strconv.FormatInt(at, 10)), ":1\r\n")
	time.Sleep(200 * time.Millisecond)
	check(t, conn, cmd("GET", "a"), "$-1\r\n")
	check(t, conn, cmd("TTL", "a"), ":-2\r\n")

	check(t, conn, cmd("SET", "a", "1"), "+OK\r\n")
	check(t, conn, cmd("EXPIRE", "a", "-1"), ":1\r\n")
	check(t, conn, cmd("EXISTS", "a"), ":0\r\n")
}

func TestBadExpire(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("SET", "a", "1"), "+OK\r\n")
	check(t, conn, cmd("EXPIRE", "a", "soon"), "-ERR value is not an integer or out of range\r\n")
	check(t, conn, cmd("PEXPIREAT", "a", "1.5"), "-ERR value is not an integer or out of range\r\n")
	for _, secs := range []string{"9223372036854775807", "9223372036854775", "-9223372036854775807"} {
		check(t, conn, cmd("EXPIRE", "a", secs), "-ERR invalid expire time in 'expire' command\r\n")
	}
	check(t, conn, cmd("TTL", "a"), ":-1\r\n")
}
