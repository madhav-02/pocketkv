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

// session is one connected client.
type session struct {
	conn     net.Conn
	w        *resp.Writer
	requests chan<- request
	done     chan int
	waiting  [][][]byte // commands we have read but not run yet
}

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()

	c := &session{
		conn:     conn,
		w:        resp.NewWriter(conn),
		requests: s.requests,
		done:     make(chan int, 1),
	}
	r := resp.NewReader(c)
	for {
		args, err := r.ReadCommand()
		if errors.Is(err, resp.ErrProtocol) {
			// the commands before the bad one were fine
			if c.run() == nil {
				c.w.Error("ERR " + err.Error())
				c.w.Flush()
			}
			return
		}
		if err != nil {
			if err != io.EOF && !errors.Is(err, os.ErrDeadlineExceeded) {
				log.Println("client", conn.RemoteAddr(), err)
			}
			return
		}
		if len(args) > 0 {
			c.waiting = append(c.waiting, args)
		}
	}
}

// Read is called by the parser when it has used up everything that arrived.
// We might have to wait here, so first run the commands and send the replies.
// This way a whole pipeline is one trip to the executor and one write.
func (c *session) Read(p []byte) (int, error) {
	if err := c.run(); err != nil {
		return 0, err
	}
	if err := c.w.Flush(); err != nil {
		return 0, err
	}
	return c.conn.Read(p)
}

func (c *session) run() error {
	for left := c.waiting; len(left) > 0; {
		c.requests <- request{cmds: left, w: c.w, done: c.done}
		left = left[<-c.done:]

		if c.w.Buffered() >= flushAt {
			if err := c.w.Flush(); err != nil {
				return err
			}
		}
	}
	clear(c.waiting)
	c.waiting = c.waiting[:0]
	return nil
}
