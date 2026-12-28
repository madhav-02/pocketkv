package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/madhav-02/pocketkv/internal/server"
)

func main() {
	host := flag.String("host", "127.0.0.1", "address to listen on")
	port := flag.Int("port", 6379, "port to listen on")
	flag.Parse()

	s, err := server.Listen(net.JoinHostPort(*host, strconv.Itoa(*port)))
	if err != nil {
		log.Fatal(err)
	}
	log.Println("listening on", s.Addr())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	go s.Serve()
	<-ctx.Done()
	stop() // second ctrl+c kills it right away

	log.Println("shutting down")
	if err := s.Close(); err != nil {
		log.Fatal(err)
	}
}
