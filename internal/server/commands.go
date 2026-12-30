package server

import (
	"fmt"
	"strings"

	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
)

type command struct {
	min, max int // number of args without the name, max -1 is no limit
	run      func(db *store.Store, args [][]byte, w *resp.Writer)
}

var commands = map[string]command{
	"ping":   {0, 1, ping},
	"echo":   {1, 1, echo},
	"set":    {2, -1, set},
	"get":    {1, 1, get},
	"del":    {1, -1, del},
	"incr":   {1, 1, incr},
	"decr":   {1, 1, decr},
	"exists": {1, -1, exists},
	"dbsize": {0, 0, dbsize},

	"expire":    {2, 2, expire},
	"pexpireat": {2, 2, pexpireat},
	"ttl":       {1, 1, ttl},
	"persist":   {1, 1, persist},

	"command": {0, -1, commandInfo},
	"config":  {1, -1, config},
	"client":  {1, -1, client},
	"select":  {1, 1, selectDB},
}

func run(db *store.Store, args [][]byte, w *resp.Writer) {
	sent := string(args[0])
	name := strings.ToLower(sent)
	args = args[1:]

	cmd, ok := commands[name]
	if !ok {
		w.Error(fmt.Sprintf("ERR unknown command '%.64s'", sent))
		return
	}
	if len(args) < cmd.min || (cmd.max >= 0 && len(args) > cmd.max) {
		w.Error("ERR wrong number of arguments for '" + name + "' command")
		return
	}
	cmd.run(db, args, w)
}

func ping(_ *store.Store, args [][]byte, w *resp.Writer) {
	if len(args) == 0 {
		w.Simple("PONG")
		return
	}
	w.Bulk(args[0])
}

func echo(_ *store.Store, args [][]byte, w *resp.Writer) {
	w.Bulk(args[0])
}
