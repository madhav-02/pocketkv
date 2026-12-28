package server

import (
	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
)

func set(db *store.Store, args [][]byte, w *resp.Writer) {
	db.Set(string(args[0]), args[1])
	w.Simple("OK")
}

func get(db *store.Store, args [][]byte, w *resp.Writer) {
	val, ok := db.Get(string(args[0]))
	if !ok {
		w.Null()
		return
	}
	w.Bulk(val)
}

func del(db *store.Store, args [][]byte, w *resp.Writer) {
	var n int64
	for _, key := range args {
		if db.Del(string(key)) {
			n++
		}
	}
	w.Int(n)
}
