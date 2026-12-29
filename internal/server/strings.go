package server

import (
	"math"
	"strconv"
	"strings"

	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
)

func set(db *store.Store, args [][]byte, w *resp.Writer) {
	key, val, opts := string(args[0]), args[1], args[2:]

	var nx, xx bool
	var ttl []byte
	var unit int64 // ms in one ttl step, 0 when there is no ttl
	for i := 0; i < len(opts); i++ {
		opt := strings.ToLower(string(opts[i]))
		switch {
		case opt == "nx" && !xx:
			nx = true
		case opt == "xx" && !nx:
			xx = true
		case (opt == "ex" || opt == "px") && unit == 0 && i+1 < len(opts):
			unit = 1
			if opt == "ex" {
				unit = 1000
			}
			i++
			ttl = opts[i]
		default:
			w.Error("ERR syntax error")
			return
		}
	}

	var at int64
	if unit != 0 {
		n, ok := parseInt(ttl)
		if !ok {
			w.Error(notInt)
			return
		}
		at, ok = expiryTime(db.Now(), n, unit)
		if !ok || n <= 0 {
			w.Error("ERR invalid expire time in 'set' command")
			return
		}
	}

	if nx || xx {
		if _, exists := db.Get(key); exists == nx {
			w.Null()
			return
		}
	}
	db.Set(key, val)
	if at != 0 {
		db.ExpireAt(key, at)
	}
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
