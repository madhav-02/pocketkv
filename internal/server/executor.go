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
	tick := time.NewTicker(cleanEvery)
	defer tick.Stop()

	for {
		select {
		case req, ok := <-s.requests:
			if !ok {
				return
			}
			run(db, req.args, req.w)
			req.done <- struct{}{}
		case <-tick.C:
			cleanup(db)
		}
	}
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
