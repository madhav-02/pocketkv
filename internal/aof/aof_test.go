package aof

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")

	l, _, err := Open(path, SyncAlways, discard{})
	if err != nil {
		t.Fatal(err)
	}
	l.Set("a", []byte("x\r\ny"), 0)
	l.Set("b", nil, 5000)
	if err := l.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	// opening again should add to the end
	l, _, err = Open(path, SyncAlways, discard{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.ExpireAt("a", 6000)
	l.Persist("a")
	l.Del("a")
	if err := l.Flush(); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "*3\r\n$3\r\nSET\r\n$1\r\na\r\n$4\r\nx\r\ny\r\n" +
		"*5\r\n$3\r\nSET\r\n$1\r\nb\r\n$0\r\n\r\n$4\r\nPXAT\r\n$4\r\n5000\r\n" +
		"*3\r\n$9\r\nPEXPIREAT\r\n$1\r\na\r\n$4\r\n6000\r\n" +
		"*2\r\n$7\r\nPERSIST\r\n$1\r\na\r\n" +
		"*2\r\n$3\r\nDEL\r\n$1\r\na\r\n"
	if string(got) != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

type fakeFile struct {
	mu      sync.Mutex
	calls   string // w for write, s for sync
	syncErr error
}

func (f *fakeFile) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls += "w"
	return len(p), nil
}

func (f *fakeFile) Sync() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls += "s"
	return f.syncErr
}

func (f *fakeFile) Close() error { return nil }

func (f *fakeFile) seen() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("never happened:", what)
}

func TestSyncAlways(t *testing.T) {
	f := &fakeFile{}
	l := newLog(f, SyncAlways, time.Hour)
	l.Del("a")
	l.Del("b")
	l.Flush()
	l.Flush() // nothing new, shouldnt touch the disk
	l.Del("c")
	l.Flush()
	if got := f.seen(); got != "wsws" {
		t.Errorf("got %q", got)
	}
}

func TestSyncNo(t *testing.T) {
	f := &fakeFile{}
	l := newLog(f, SyncNo, time.Millisecond)
	l.Del("a")
	l.Flush()
	time.Sleep(20 * time.Millisecond)
	if got := f.seen(); got != "w" {
		t.Errorf("got %q", got)
	}
	l.Close()
	if got := f.seen(); got != "ws" {
		t.Errorf("close should sync, got %q", got)
	}
}

func TestSyncInBackground(t *testing.T) {
	f := &fakeFile{}
	l := newLog(f, SyncEverySec, 5*time.Millisecond)
	defer l.Close()

	l.Del("a")
	l.Flush()
	waitFor(t, "sync", func() bool { return f.seen() == "ws" })
	time.Sleep(30 * time.Millisecond)
	if got := f.seen(); got != "ws" {
		t.Errorf("synced again with nothing new, got %q", got)
	}
}

func TestSyncErrorSticks(t *testing.T) {
	bad := errors.New("disk is dying")
	for _, mode := range []SyncMode{SyncAlways, SyncEverySec} {
		t.Run(string(mode), func(t *testing.T) {
			f := &fakeFile{syncErr: bad}
			l := newLog(f, mode, 5*time.Millisecond)
			defer l.Close()
			l.Del("a")
			l.Flush()
			waitFor(t, "error", func() bool { return l.Err() == bad })

			f.mu.Lock()
			f.syncErr = nil
			f.mu.Unlock()
			l.Del("b")
			if err := l.Flush(); err != bad {
				t.Errorf("got %v", err)
			}
			if err := l.Close(); !errors.Is(err, bad) {
				t.Errorf("close hides the error, got %v", err)
			}
		})
	}
}

func TestParseSyncMode(t *testing.T) {
	for _, s := range []string{"always", "everysec", "no"} {
		if m, err := ParseSyncMode(s); err != nil || string(m) != s {
			t.Errorf("%s: got %q, %v", s, m, err)
		}
	}
	if _, err := ParseSyncMode("sometimes"); err == nil {
		t.Error("should not accept anything else")
	}
}
