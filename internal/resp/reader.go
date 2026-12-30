package resp

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
)

const (
	maxArgs    = 1 << 20
	MaxCommand = 64 << 20
	bufferSize = 16 << 10
)

var ErrProtocol = errors.New("Protocol error")

type Reader struct {
	r   *bufio.Reader
	max int
	pos int64
}

func NewReader(r io.Reader) *Reader {
	return NewReaderLimit(r, MaxCommand)
}

// NewReaderLimit refuses commands with more than max bytes of arguments.
func NewReaderLimit(r io.Reader, max int) *Reader {
	return &Reader{r: bufio.NewReaderSize(r, bufferSize), max: max}
}

// Pos is how many bytes the commands took so far.
func (r *Reader) Pos() int64 {
	return r.pos
}

// ReadCommand blocks until a full command is here. io.EOF means the client
// left between commands, io.ErrUnexpectedEOF means it left in the middle.
func (r *Reader) ReadCommand() ([][]byte, error) {
	n, err := r.readLen('*', maxArgs)
	if err != nil {
		return nil, err
	}

	// not allocating n slots here, client can claim a million and send nothing
	var args [][]byte
	left := r.max
	for range n {
		arg, err := r.readBulk(left)
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}
		left -= len(arg)
		args = append(args, arg)
	}
	return args, nil
}

func (r *Reader) readBulk(max int) ([]byte, error) {
	n, err := r.readLen('$', max)
	if err != nil {
		return nil, err
	}

	buf := make([]byte, n+2)
	if _, err := io.ReadFull(r.r, buf); err != nil {
		return nil, err
	}
	r.pos += int64(len(buf))
	if !bytes.HasSuffix(buf, []byte("\r\n")) {
		return nil, fmt.Errorf("%w: string is longer than its length", ErrProtocol)
	}
	return buf[:n:n], nil
}

func (r *Reader) readLen(kind byte, max int) (int, error) {
	line, err := r.r.ReadSlice('\n')
	if err == bufio.ErrBufferFull {
		return 0, fmt.Errorf("%w: line too long", ErrProtocol)
	}
	// before the EOF check, garbage is garbage even if its cut off
	if len(line) > 0 && line[0] != kind {
		return 0, fmt.Errorf("%w: expected '%c', got %q", ErrProtocol, kind, line[0])
	}
	if err == io.EOF && len(line) > 0 {
		return 0, io.ErrUnexpectedEOF
	}
	if err != nil {
		return 0, err
	}
	r.pos += int64(len(line))

	num, ok := bytes.CutSuffix(line[1:], []byte("\r\n"))
	if !ok {
		return 0, fmt.Errorf("%w: line should end with \\r\\n", ErrProtocol)
	}
	n, err := strconv.Atoi(string(num))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%w: invalid length", ErrProtocol)
	}
	if n > max {
		return 0, fmt.Errorf("%w: command too big", ErrProtocol)
	}
	return n, nil
}
