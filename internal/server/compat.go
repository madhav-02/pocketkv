package server

import (
	"strings"

	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
)

// Clients send these on their own when they connect. We answer just enough
// to keep them happy.

func commandInfo(_ *store.Store, _ [][]byte, w *resp.Writer) {
	w.Array(0)
}

func config(_ *store.Store, args [][]byte, w *resp.Writer) {
	if !strings.EqualFold(string(args[0]), "get") {
		w.Error("ERR only CONFIG GET is supported")
		return
	}
	w.Array(0)
}

func client(_ *store.Store, args [][]byte, w *resp.Writer) {
	switch strings.ToLower(string(args[0])) {
	case "setname", "setinfo":
		w.Simple("OK")
	default:
		w.Error("ERR unsupported CLIENT subcommand")
	}
}

func selectDB(_ *store.Store, args [][]byte, w *resp.Writer) {
	if string(args[0]) != "0" {
		w.Error("ERR DB index is out of range")
		return
	}
	w.Simple("OK")
}
