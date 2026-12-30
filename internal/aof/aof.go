package aof

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/madhav-02/pocketkv/internal/resp"
)

// SyncMode says when data is forced from the OS memory to the real disk.
type SyncMode string

const (
	SyncAlways   SyncMode = "always"   // before every reply
	SyncEverySec SyncMode = "everysec" // in the background
	SyncNo       SyncMode = "no"       // whenever the OS wants
)

func ParseSyncMode(s string) (SyncMode, error) {
	switch m := SyncMode(s); m {
	case SyncAlways, SyncEverySec, SyncNo:
		return m, nil
	}
	return "", fmt.Errorf("unknown sync mode %q, use always, everysec or no", s)
}

type file interface {
	io.WriteCloser
	Sync() error
}

// Log is an append only file of every change, in the same format clients use.
// It has the result of a command and not the command itself, INCR is saved
// as a SET with the new value. Expiry is always an exact time.
type Log struct {
	f    file
	w    *resp.Writer
	mode SyncMode

	closeOnce sync.Once
	stop      chan struct{}
	stopped   chan struct{}

	mu    sync.Mutex
	dirty bool // something was written but not synced
	err   error
}

// Open gives everything already in the log to t, new changes go after it.
func Open(path string, mode SyncMode, t Target) (*Log, Loaded, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return nil, Loaded{}, err
	}
	loaded, err := prepare(f, t)
	if err != nil {
		f.Close()
		return nil, Loaded{}, fmt.Errorf("%s: %w", path, err)
	}
	return newLog(f, mode, time.Second), loaded, nil
}

func prepare(f *os.File, t Target) (Loaded, error) {
	// has to be first. The end of the log looks broken while another server
	// is writing it, and load would cut it off
	if err := lock(f); err != nil {
		return Loaded{}, err
	}
	// a new file can disappear in a power cut if its folder isnt synced too
	if err := syncDir(filepath.Dir(f.Name())); err != nil {
		return Loaded{}, err
	}
	return load(f, t)
}

func newLog(f file, mode SyncMode, every time.Duration) *Log {
	l := &Log{
		f:       f,
		w:       resp.NewWriter(f),
		mode:    mode,
		stop:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
	if mode == SyncEverySec {
		go l.syncLoop(every)
	} else {
		close(l.stopped)
	}
	return l
}

func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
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

// Flush writes what was added since the last one, and syncs it in always
// mode. Once it fails it keeps failing. The file may end with half a record,
// and after a failed sync the OS can forget the data and say the next one is ok.
func (l *Log) Flush() error {
	if err := l.Err(); err != nil {
		return err
	}
	if l.w.Buffered() == 0 {
		return nil
	}

	err := l.w.Flush()
	if err == nil && l.mode == SyncAlways {
		err = l.f.Sync()
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.dirty = true
	if l.err == nil {
		l.err = err
	}
	return l.err
}

// Err is the first write or sync that failed, also from the background.
func (l *Log) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

func (l *Log) Close() error {
	var err error
	l.closeOnce.Do(func() {
		close(l.stop)
		<-l.stopped
		err = errors.Join(l.Err(), l.f.Sync(), l.f.Close())
	})
	return err
}

func (l *Log) syncLoop(every time.Duration) {
	defer close(l.stopped)
	tick := time.NewTicker(every)
	defer tick.Stop()

	for {
		select {
		case <-l.stop:
			return
		case <-tick.C:
			l.syncIfDirty()
		}
	}
}

func (l *Log) syncIfDirty() {
	l.mu.Lock()
	dirty := l.dirty
	l.dirty = false
	l.mu.Unlock()
	if !dirty {
		return
	}

	// not holding the lock here, sync is slow and Flush would have to wait
	if err := l.f.Sync(); err != nil {
		l.mu.Lock()
		if l.err == nil {
			l.err = err
		}
		l.mu.Unlock()
	}
}

func (l *Log) add(args ...string) {
	l.w.Array(len(args))
	for _, a := range args {
		l.w.Bulk([]byte(a))
	}
}
