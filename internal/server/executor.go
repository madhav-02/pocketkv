package server

import (
	"time"

	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
)

const (
	cleanEvery  = 100 * time.Millisecond
	cleanBudget = 5 * time.Millisecond
	cleanSample = 20
)

type request struct {
	args [][]byte
	w    *resp.Writer
	done chan struct{}
}

// execute is the only goroutine that runs commands, thats why the data
// needs no locks. It should never touch the network, one slow client
// would block everybody.
func (s *Server) execute() {
	defer close(s.stopped)
	db := store.New()
	if s.log != nil {
		db.SetJournal(s.log)
	}
	broken := false
	tick := time.NewTicker(cleanEvery)
	defer tick.Stop()

	for {
		select {
		case req, ok := <-s.requests:
			if !ok {
				return
			}
			if broken {
				req.w.Error(logFailed)
			} else if err := s.runAndLog(db, req); err != nil {
				broken = true
				s.failed <- err
			}
			req.done <- struct{}{}
		case <-tick.C:
			cleanup(db)
		}
	}
}

const logFailed = "ERR could not write to the log, server is stopping"

func (s *Server) runAndLog(db *store.Store, req request) error {
	before := req.w.Buffered()
	run(db, req.args, req.w)
	if s.log == nil {
		return nil
	}

	err := s.log.Flush()
	if err != nil {
		// the reply is probably OK but its not on disk, so take it back
		req.w.Truncate(before)
		req.w.Error(logFailed)
	}
	return err
}

// cleanup checks a few random keys. If many of them were expired there are
// probably more, so it goes again until the time is up.
func cleanup(db *store.Store) {
	start := time.Now()
	for time.Since(start) < cleanBudget {
		if db.DeleteExpired(cleanSample) <= cleanSample/4 {
			return
		}
	}
}
