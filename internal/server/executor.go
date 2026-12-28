package server

import (
	"github.com/madhav-02/pocketkv/internal/resp"
	"github.com/madhav-02/pocketkv/internal/store"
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
	for req := range s.requests {
		run(db, req.args, req.w)
		req.done <- struct{}{}
	}
}
