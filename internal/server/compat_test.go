package server

import "testing"

func TestClientSetup(t *testing.T) {
	conn := dial(t, startServer(t))

	check(t, conn, cmd("COMMAND", "DOCS"), "*0\r\n")
	check(t, conn, cmd("CONFIG", "GET", "save"), "*0\r\n")
	check(t, conn, cmd("CONFIG", "SET", "save", ""), "-ERR only CONFIG GET is supported\r\n")
	check(t, conn, cmd("CLIENT", "SETINFO", "LIB-NAME", "x"), "+OK\r\n")
	check(t, conn, cmd("SELECT", "0"), "+OK\r\n")
	check(t, conn, cmd("SELECT", "1"), "-ERR DB index is out of range\r\n")
}
