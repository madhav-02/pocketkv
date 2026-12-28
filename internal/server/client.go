package server

import (
	"errors"
	"io"
	"log"
	"net"
	"os"

	"github.com/madhav-02/pocketkv/internal/resp"
)

const flushAt = 64 << 10

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()

	w := resp.NewWriter(conn)
	r := resp.NewReader(flushReader{conn, w})
	done := make(chan struct{}, 1)
	for {
		args, err := r.ReadCommand()
		if errors.Is(err, resp.ErrProtocol) {
			w.Error("ERR " + err.Error())
			w.Flush()
			return
		}
		if err != nil {
			if err != io.EOF && !errors.Is(err, os.ErrDeadlineExceeded) {
				log.Println("client", conn.RemoteAddr(), err)
			}
			return
		}
		if len(args) == 0 {
			continue
		}

		s.requests <- request{args, w, done}
		<-done

		if w.Buffered() >= flushAt {
			if err := w.Flush(); err != nil {
				return
			}
		}
	}
}

// Sends pending replies only when we are about to wait for more input,
// so a pipeline of 100 commands dont need 100 writes.
type flushReader struct {
	conn net.Conn
	w    *resp.Writer
}

func (f flushReader) Read(p []byte) (int, error) {
	if err := f.w.Flush(); err != nil {
		return 0, err
	}
	return f.conn.Read(p)
}
