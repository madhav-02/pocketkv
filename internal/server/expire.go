package server

import (
	"math"

	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
)

func expire(db *store.Store, args [][]byte, w *resp.Writer) {
	secs, ok := parseInt(args[1])
	if !ok {
		w.Error(notInt)
		return
	}
	now := db.Now()
	if secs > (math.MaxInt64-now)/1000 || secs < math.MinInt64/1000 {
		w.Error("ERR invalid expire time in 'expire' command")
		return
	}
	expireAt(db, args[0], now+secs*1000, w)
}

func pexpireat(db *store.Store, args [][]byte, w *resp.Writer) {
	at, ok := parseInt(args[1])
	if !ok {
		w.Error(notInt)
		return
	}
	expireAt(db, args[0], at, w)
}

func expireAt(db *store.Store, key []byte, at int64, w *resp.Writer) {
	if db.ExpireAt(string(key), at) {
		w.Int(1)
	} else {
		w.Int(0)
	}
}

func ttl(db *store.Store, args [][]byte, w *resp.Writer) {
	at, ok := db.ExpiresAt(string(args[0]))
	switch {
	case !ok:
		w.Int(-2)
	case at == 0:
		w.Int(-1)
	default:
		// round to the nearest second, redis does it like this too
		left := max(at-db.Now(), 0)
		w.Int(left/1000 + (left%1000+500)/1000)
	}
}

func persist(db *store.Store, args [][]byte, w *resp.Writer) {
	if db.Persist(string(args[0])) {
		w.Int(1)
	} else {
		w.Int(0)
	}
}
