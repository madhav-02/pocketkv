package server

import (
	"fmt"
	"strings"

	"github.com/madhav-02/pocketkv/internal/resp"
)

func run(args [][]byte, w *resp.Writer) {
	name := strings.ToLower(string(args[0]))
	args = args[1:]

	switch name {
	case "ping":
		switch len(args) {
		case 0:
			w.Simple("PONG")
		case 1:
			w.Bulk(args[0])
		default:
			wrongArgs(w, name)
		}
	case "echo":
		if len(args) != 1 {
			wrongArgs(w, name)
			return
		}
		w.Bulk(args[0])
	default:
		w.Error(fmt.Sprintf("ERR unknown command '%.64s'", name))
	}
}

func wrongArgs(w *resp.Writer, name string) {
	w.Error("ERR wrong number of arguments for '" + name + "' command")
}
