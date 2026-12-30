package server

import (
	"time"

	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
)

const (
	maxBatch = 1024 // commands

	cleanEvery  = 100 * time.Millisecond
	cleanBudget = 5 * time.Millisecond
	cleanSample = 20

	logFailed = "ERR could not write to the log, server is stopping"
)

// request is one or more commands from the same client.
type request struct {
	cmds [][][]byte
	w    *resp.Writer
	done chan int // gets how many of cmds are finished

	before int // size of w at the start
	ran    int
}

// execute is the only goroutine that runs commands, thats why the data
// needs no locks. It should never touch the network, one slow client
// would block everybody.
func (s *Server) execute(db *store.Store) {
	defer close(s.stopped)
	tick := time.NewTicker(cleanEvery)
	defer tick.Stop()

	var batch []request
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
	for n := len(batch[0].cmds); n < maxBatch; {
		select {
		case req := <-s.requests:
			batch = append(batch, req)
			n += len(req.cmds)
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

	for i := range batch {
		batch[i].before = batch[i].w.Buffered()
		if err == nil {
			batch[i].run(db)
		}
	}
	if s.log != nil && err == nil {
		err = s.log.Flush()
	}

	for i := range batch {
		req := &batch[i]
		if err != nil {
			req.fail()
		}
		req.done <- req.ran
	}
	return err
}

// run stops early when there is a lot to send back, or a pipeline of big
// GETs would fill up the memory. The client sends the rest again.
func (r *request) run(db *store.Store) {
	for _, args := range r.cmds {
		run(db, args, r.w)
		r.ran++
		if r.w.Buffered() >= flushAt {
			return
		}
	}
}

// fail replaces all replies with an error, even a GET could have seen
// something that wasnt saved.
func (r *request) fail() {
	r.w.Truncate(r.before)
	for range r.cmds {
		r.w.Error(logFailed)
	}
	r.ran = len(r.cmds)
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
