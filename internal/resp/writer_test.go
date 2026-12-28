package resp

import (
	"bytes"
	"testing"
)

func TestWriter(t *testing.T) {
	tests := []struct {
		name  string
		write func(*Writer)
		want  string
	}{
		{"simple", func(w *Writer) { w.Simple("OK") }, "+OK\r\n"},
		{"error", func(w *Writer) { w.Error("ERR bad") }, "-ERR bad\r\n"},
		{"error with newline", func(w *Writer) { w.Error("ERR a\r\n+OK") }, "-ERR a  +OK\r\n"},
		{"int", func(w *Writer) { w.Int(-42) }, ":-42\r\n"},
		{"bulk", func(w *Writer) { w.Bulk([]byte("a\r\nb")) }, "$4\r\na\r\nb\r\n"},
		{"empty bulk", func(w *Writer) { w.Bulk(nil) }, "$0\r\n\r\n"},
		{"null", func(w *Writer) { w.Null() }, "$-1\r\n"},
		{"array", func(w *Writer) { w.Array(1); w.Int(7) }, "*1\r\n:7\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := NewWriter(&buf)
			tt.write(w)
			if err := w.Flush(); err != nil {
				t.Fatal(err)
			}
			if buf.String() != tt.want {
				t.Errorf("got %q, want %q", buf.String(), tt.want)
			}
		})
	}
}
