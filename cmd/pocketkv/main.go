package main

import (
	"flag"
	"log"
	"net"
	"strconv"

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

	if err := s.Serve(); err != nil {
		log.Fatal(err)
	}
}
