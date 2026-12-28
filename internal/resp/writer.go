package resp

import (
	"bufio"
	"io"
	"strconv"
	"strings"
)

// Errors arent returned from each call, bufio remembers the first one
// and Flush gives it back.
type Writer struct {
	w *bufio.Writer
}

func NewWriter(w io.Writer) *Writer {
	return &Writer{w: bufio.NewWriter(w)}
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
	w.w.Write(b)
	w.w.WriteString("\r\n")
}

func (w *Writer) Null() {
	w.line('$', "-1")
}

func (w *Writer) Array(n int) {
	w.line('*', strconv.Itoa(n))
}

func (w *Writer) Flush() error {
	return w.w.Flush()
}

var noNewlines = strings.NewReplacer("\r", " ", "\n", " ")

func (w *Writer) line(kind byte, s string) {
	w.w.WriteByte(kind)
	// a newline in here would look like a second reply to the client
	noNewlines.WriteString(w.w, s)
	w.w.WriteString("\r\n")
}
