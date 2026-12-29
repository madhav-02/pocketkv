package server

import (
	"time"

	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
)

const (
	maxBatch = 128

	cleanEvery  = 100 * time.Millisecond
	cleanBudget = 5 * time.Millisecond
	cleanSample = 20

	logFailed = "ERR could not write to the log, server is stopping"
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
	tick := time.NewTicker(cleanEvery)
	defer tick.Stop()

	batch := make([]request, 0, maxBatch)
	broken := false
	for {
		var err error
		select {
		case req, ok := <-s.requests:
			if !ok {
				return
			}
			batch = s.addWaiting(append(batch, req))
			err = s.runBatch(db, batch)
			clear(batch)
			batch = batch[:0]
		case <-tick.C:
			cleanup(db)
			if s.log != nil {
				err = s.log.Err()
			}
		}
		if err != nil && !broken {
			broken = true
			s.failed <- err
		}
	}
}

// addWaiting takes the requests that are already here, without waiting for
// more. They can all share one disk sync.
func (s *Server) addWaiting(batch []request) []request {
	for len(batch) < maxBatch {
		select {
		case req := <-s.requests:
			batch = append(batch, req)
		default:
			return batch
		}
	}
	return batch
}

// runBatch doesnt let any client see its reply until the log is written.
func (s *Server) runBatch(db *store.Store, batch []request) error {
	var err error
	if s.log != nil {
		err = s.log.Err()
	}

	var before [maxBatch]int
	for i, req := range batch {
		before[i] = req.w.Buffered()
		if err == nil {
			run(db, req.args, req.w)
		}
	}
	if s.log != nil && err == nil {
		err = s.log.Flush()
	}

	for i, req := range batch {
		if err != nil {
			// even a GET could have seen something that wasnt saved
			req.w.Truncate(before[i])
			req.w.Error(logFailed)
		}
		req.done <- struct{}{}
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
