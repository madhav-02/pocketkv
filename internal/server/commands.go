package server

import (
	"fmt"
	"strings"

	"github.com/madhav-02/pocketkv/internal/resp"
)

type command struct {
	min, max int // number of args without the name, max -1 is no limit
	run      func(args [][]byte, w *resp.Writer)
}

var commands = map[string]command{
	"ping": {0, 1, ping},
	"echo": {1, 1, echo},
}

func run(args [][]byte, w *resp.Writer) {
	name := strings.ToLower(string(args[0]))
	args = args[1:]

	cmd, ok := commands[name]
	if !ok {
		w.Error(fmt.Sprintf("ERR unknown command '%.64s'", name))
		return
	}
	if len(args) < cmd.min || (cmd.max >= 0 && len(args) > cmd.max) {
		w.Error("ERR wrong number of arguments for '" + name + "' command")
		return
	}
	cmd.run(args, w)
}

func ping(args [][]byte, w *resp.Writer) {
	if len(args) == 0 {
		w.Simple("PONG")
		return
	}
	w.Bulk(args[0])
}

func echo(args [][]byte, w *resp.Writer) {
	w.Bulk(args[0])
}
