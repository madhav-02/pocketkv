package main

import (
	"flag"
	"fmt"
	"net"
	"strconv"
)

func main() {
	host := flag.String("host", "127.0.0.1", "address to listen on")
	port := flag.Int("port", 6379, "port to listen on")
	flag.Parse()

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	fmt.Println("pocketkv will listen on", addr)
}
