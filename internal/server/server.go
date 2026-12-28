package server

import (
	"errors"
	"io"
	"log"
	"net"
	"time"

	"github.com/madhav-02/pocketkv/internal/resp"
)

type Server struct {
	ln net.Listener
}

func Listen(addr string) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &Server{ln: ln}, nil
}

func (s *Server) Addr() net.Addr {
	return s.ln.Addr()
}

func (s *Server) Serve() error {
	for {
		conn, err := s.ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			// usually too many open files, wait a bit and try again
			log.Println("accept:", err)
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go s.handle(conn)
	}
}

func (s *Server) Close() error {
	return s.ln.Close()
}

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()

	w := resp.NewWriter(conn)
	r := resp.NewReader(flushReader{conn, w})
	for {
		args, err := r.ReadCommand()
		if errors.Is(err, resp.ErrProtocol) {
			w.Error("ERR " + err.Error())
			w.Flush()
			return
		}
		if err != nil {
			if err != io.EOF {
				log.Println("client", conn.RemoteAddr(), err)
			}
			return
		}
		if len(args) > 0 {
			run(args, w)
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
