package server

import (
	"math"
	"strconv"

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

func exists(db *store.Store, args [][]byte, w *resp.Writer) {
	var n int64
	for _, key := range args {
		if _, ok := db.Get(string(key)); ok {
			n++
		}
	}
	w.Int(n)
}

func incr(db *store.Store, args [][]byte, w *resp.Writer) {
	addTo(db, string(args[0]), 1, w)
}

func decr(db *store.Store, args [][]byte, w *resp.Writer) {
	addTo(db, string(args[0]), -1, w)
}

func addTo(db *store.Store, key string, delta int64, w *resp.Writer) {
	var n int64
	if val, ok := db.Get(key); ok {
		if n, ok = parseInt(val); !ok {
			w.Error(notInt)
			return
		}
	}

	if (delta > 0 && n > math.MaxInt64-delta) || (delta < 0 && n < math.MinInt64-delta) {
		w.Error("ERR increment or decrement would overflow")
		return
	}
	n += delta
	db.Update(key, strconv.AppendInt(nil, n, 10))
	w.Int(n)
}

const notInt = "ERR value is not an integer or out of range"

func parseInt(b []byte) (int64, bool) {
	n, err := strconv.ParseInt(string(b), 10, 64)
	// ParseInt is fine with "+5" and "007" but redis isnt
	if err != nil || strconv.FormatInt(n, 10) != string(b) {
		return 0, false
	}
	return n, true
}

func dbsize(db *store.Store, _ [][]byte, w *resp.Writer) {
	w.Int(int64(db.Len()))
}
