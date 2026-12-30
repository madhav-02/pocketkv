package server

import (
	"errors"
	"log"
	"net"
	"sync"
	"time"

	"github.com/madhav-02/pocketkv/internal/aof"
	"github.com/madhav-02/pocketkv/internal/store"
)

type Server struct {
	ln  net.Listener
	log *aof.Log // nil if nothing should be saved
	wg  sync.WaitGroup

	requests chan request
	stopped  chan struct{}
	failed   chan error

	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	closed bool
}

// Listen takes over the store and the log, dont use them after this. Close
// also closes the log.
func Listen(addr string, db *store.Store, l *aof.Log) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s := &Server{
		ln:       ln,
		log:      l,
		requests: make(chan request),
		stopped:  make(chan struct{}),
		failed:   make(chan error, 1),
		conns:    make(map[net.Conn]struct{}),
	}
	if l != nil {
		db.SetJournal(l)
	}
	go s.execute(db)
	return s, nil
}

func (s *Server) Addr() net.Addr {
	return s.ln.Addr()
}

// Failed gets an error if the log cant be written. The server refuses all
// commands after that and should be closed.
func (s *Server) Failed() <-chan error {
	return s.failed
}

func (s *Server) Serve() {
	for {
		conn, err := s.ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			// usually too many open files, wait a bit and try again
			log.Println("accept:", err)
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if !s.add(conn) {
			conn.Close()
			return
		}
		go func() {
			defer s.remove(conn)
			s.handle(conn)
		}()
	}
}

// Close stops taking new clients and lets the current ones finish whatever
// we already read from them. Anything still on the wire is dropped.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	err := s.ln.Close()
	now := time.Now()
	for conn := range s.conns {
		conn.SetReadDeadline(now)
		// dont wait forever for a client that stopped reading
		conn.SetWriteDeadline(now.Add(time.Second))
	}
	s.mu.Unlock()

	s.wg.Wait()
	close(s.requests)
	<-s.stopped
	if s.log != nil {
		err = errors.Join(err, s.log.Close())
	}
	return err
}

func (s *Server) add(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.conns[conn] = struct{}{}
	s.wg.Add(1)
	return true
}

func (s *Server) remove(conn net.Conn) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
	s.wg.Done()
}
