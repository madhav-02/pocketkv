package aof

import (
	"os"
	"strconv"

	"github.com/madhav-02/pocketkv/internal/resp"
)

// Log is an append only file of every change, in the same format clients use.
// It has the result of a command and not the command itself, INCR is saved
// as a SET with the new value. Expiry is always an exact time.
type Log struct {
	f *os.File
	w *resp.Writer
}

func Open(path string) (*Log, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &Log{f: f, w: resp.NewWriter(f)}, nil
}

// Set is one record even with an expiry. With two, a crash in between would
// leave a key that never expires.
func (l *Log) Set(key string, val []byte, at int64) {
	if at == 0 {
		l.add("SET", key, string(val))
		return
	}
	l.add("SET", key, string(val), "PXAT", strconv.FormatInt(at, 10))
}

func (l *Log) Del(key string) {
	l.add("DEL", key)
}

func (l *Log) ExpireAt(key string, at int64) {
	l.add("PEXPIREAT", key, strconv.FormatInt(at, 10))
}

func (l *Log) Persist(key string) {
	l.add("PERSIST", key)
}

// Flush writes what was added since the last one. If it fails the file may
// end with half a record, so dont write to it again.
func (l *Log) Flush() error {
	return l.w.Flush()
}

func (l *Log) Close() error {
	return l.f.Close()
}

func (l *Log) add(args ...string) {
	l.w.Array(len(args))
	for _, a := range args {
		l.w.Bulk([]byte(a))
	}
}
