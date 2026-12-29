package resp

import (
	"io"
	"strconv"
	"strings"
)

const keepBuffer = 64 << 10

// Writer keeps replies in memory, nothing goes to the network until Flush.
type Writer struct {
	dst io.Writer
	buf []byte
}

func NewWriter(dst io.Writer) *Writer {
	return &Writer{dst: dst}
}

func (w *Writer) Simple(s string) {
	w.line('+', s)
}

func (w *Writer) Error(msg string) {
	w.line('-', msg)
}

func (w *Writer) Int(n int64) {
	w.line(':', strconv.FormatInt(n, 10))
}

func (w *Writer) Bulk(b []byte) {
	w.line('$', strconv.Itoa(len(b)))
	w.buf = append(w.buf, b...)
	w.buf = append(w.buf, "\r\n"...)
}

func (w *Writer) Null() {
	w.line('$', "-1")
}

func (w *Writer) Array(n int) {
	w.line('*', strconv.Itoa(n))
}

func (w *Writer) Buffered() int {
	return len(w.buf)
}

// Truncate drops replies after the first n bytes that are buffered.
func (w *Writer) Truncate(n int) {
	w.buf = w.buf[:n]
}

func (w *Writer) Flush() error {
	if len(w.buf) == 0 {
		return nil
	}
	_, err := w.dst.Write(w.buf)
	w.buf = w.buf[:0]
	if cap(w.buf) > keepBuffer {
		w.buf = nil // one huge reply shouldnt hold memory forever
	}
	return err
}

var noNewlines = strings.NewReplacer("\r", " ", "\n", " ")

func (w *Writer) line(kind byte, s string) {
	w.buf = append(w.buf, kind)
	// a newline in here would look like a second reply to the client
	w.buf = append(w.buf, noNewlines.Replace(s)...)
	w.buf = append(w.buf, "\r\n"...)
}
