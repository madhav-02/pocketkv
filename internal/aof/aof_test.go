package aof

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")

	l, err := Open(path)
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
	l, err = Open(path)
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
