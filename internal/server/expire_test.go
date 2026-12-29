package server

import (
	"bufio"
	"io"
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

func TestCleanupWithoutReads(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("SET", "keep", "1"), "+OK\r\n")
	for i := range 200 {
		check(t, conn, cmd("SET", "k"+strconv.Itoa(i), "1", "PX", "50"), "+OK\r\n")
	}

	// DBSIZE doesnt look at the keys, so only the cleanup can bring it down.
	// It can leave a few behind for later so dont expect exactly 1 right away.
	r := bufio.NewReader(conn)
	last := ""
	for range 40 {
		time.Sleep(50 * time.Millisecond)
		if _, err := io.WriteString(conn, cmd("DBSIZE")); err != nil {
			t.Fatal(err)
		}
		var err error
		if last, err = r.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
		if last == ":1\r\n" {
			return
		}
	}
	t.Fatalf("still %q keys", last)
}
