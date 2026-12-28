package resp

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
)

var ErrProtocol = errors.New("Protocol error")

type Reader struct {
	r *bufio.Reader
}

func NewReader(r io.Reader) *Reader {
	return &Reader{r: bufio.NewReader(r)}
}

// ReadCommand blocks until a full command is here. io.EOF means the client
// left between commands, io.ErrUnexpectedEOF means it left in the middle.
func (r *Reader) ReadCommand() ([][]byte, error) {
	n, err := r.readLen('*')
	if err != nil {
		return nil, err
	}

	var args [][]byte
	for range n {
		arg, err := r.readBulk()
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
	}
	return args, nil
}

func (r *Reader) readBulk() ([]byte, error) {
	n, err := r.readLen('$')
	if err != nil {
		return nil, err
	}

	buf := make([]byte, n+2)
	if _, err := io.ReadFull(r.r, buf); err != nil {
		return nil, err
	}
	if !bytes.HasSuffix(buf, []byte("\r\n")) {
		return nil, fmt.Errorf("%w: string is longer than its length", ErrProtocol)
	}
	return buf[:n:n], nil
}

func (r *Reader) readLen(kind byte) (int, error) {
	line, err := r.r.ReadSlice('\n')
	if err == bufio.ErrBufferFull {
		return 0, fmt.Errorf("%w: line too long", ErrProtocol)
	}
	if err == io.EOF && len(line) > 0 {
		return 0, io.ErrUnexpectedEOF
	}
	if err != nil {
		return 0, err
	}

	if line[0] != kind {
		return 0, fmt.Errorf("%w: expected '%c', got %q", ErrProtocol, kind, line[0])
	}
	num, ok := bytes.CutSuffix(line[1:], []byte("\r\n"))
	if !ok {
		return 0, fmt.Errorf("%w: line should end with \\r\\n", ErrProtocol)
	}
	n, err := strconv.Atoi(string(num))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%w: invalid length", ErrProtocol)
	}
	return n, nil
}
