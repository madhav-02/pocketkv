package server

import "github.com/madhav-02/pocketkv/internal/resp"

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
	for req := range s.requests {
		run(req.args, req.w)
		req.done <- struct{}{}
	}
}
