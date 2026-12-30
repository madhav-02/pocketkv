package resp

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func join(args [][]byte) string {
	var s []string
	for _, a := range args {
		s = append(s, string(a))
	}
	return strings.Join(s, "|")
}

func TestReadPipelined(t *testing.T) {
	in := "*2\r\n$3\r\nGET\r\n$1\r\na\r\n*3\r\n$3\r\nSET\r\n$1\r\nb\r\n$4\r\nx\r\ny\r\n*1\r\n$0\r\n\r\n"
	want := []string{"GET|a", "SET|b|x\r\ny", ""}

	readers := map[string]io.Reader{
		"all at once":    strings.NewReader(in),
		"byte at a time": iotest.OneByteReader(strings.NewReader(in)),
	}
	for name, src := range readers {
		t.Run(name, func(t *testing.T) {
			r := NewReader(src)
			for _, w := range want {
				args, err := r.ReadCommand()
				if err != nil {
					t.Fatal(err)
				}
				if got := join(args); got != w {
					t.Errorf("got %q, want %q", got, w)
				}
			}
			if _, err := r.ReadCommand(); err != io.EOF {
				t.Errorf("got %v, want EOF", err)
			}
		})
	}
}

func TestReadCutOff(t *testing.T) {
	full := "*2\r\n$3\r\nGET\r\n$1\r\na\r\n"
	for i := 1; i < len(full); i++ {
		_, err := NewReader(strings.NewReader(full[:i])).ReadCommand()
		if err != io.ErrUnexpectedEOF {
			t.Errorf("%q: got %v", full[:i], err)
		}
	}
}

func TestReadBadInput(t *testing.T) {
	inputs := []string{
		"GET a\r\n",
		"\r\n",
		"*x\r\n",
		"*\r\n",
		"*-1\r\n",
		"*1\n",
		"*1\r\n:3\r\n",
		"*1\r\n$-1\r\n",
		"*1\r\n$3\r\nGETxx",
		"*" + strings.Repeat("1", 2*bufferSize),
		"*1048577\r\n",
		"*1\r\n$67108865\r\n",
		"*1\r\n$9223372036854775807\r\n",
		"*2\r\n$1\r\na\r\n$67108864\r\n",
	}
	for _, in := range inputs {
		_, err := NewReader(strings.NewReader(in)).ReadCommand()
		if !errors.Is(err, ErrProtocol) {
			t.Errorf("%.20q: got %v", in, err)
		}
	}
}

func FuzzReadCommand(f *testing.F) {
	f.Add([]byte("*2\r\n$3\r\nGET\r\n$1\r\na\r\n"))
	f.Add([]byte("*1\r\n$0\r\n\r\n*0\r\n"))
	f.Add([]byte("*1\r\n$-1\r\n"))

	f.Fuzz(func(t *testing.T, in []byte) {
		args, err := NewReader(bytes.NewReader(in)).ReadCommand()
		if err != nil {
			return
		}

		// whatever we parsed should survive being written and read again
		var buf bytes.Buffer
		w := NewWriter(&buf)
		w.Array(len(args))
		for _, a := range args {
			w.Bulk(a)
		}
		w.Flush()

		again, err := NewReader(&buf).ReadCommand()
		if err != nil {
			t.Fatal(err)
		}
		if len(again) != len(args) {
			t.Fatalf("got %d args, want %d", len(again), len(args))
		}
		for i := range args {
			if !bytes.Equal(args[i], again[i]) {
				t.Fatalf("arg %d: got %q, want %q", i, again[i], args[i])
			}
		}
	})
}
