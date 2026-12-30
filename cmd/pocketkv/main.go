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
	"time"

	"github.com/madhav-02/pocketkv/internal/aof"
	"github.com/madhav-02/pocketkv/internal/server"
	"github.com/madhav-02/pocketkv/internal/store"
)

func main() {
	host := flag.String("host", "127.0.0.1", "address to listen on")
	port := flag.Int("port", 6379, "port to listen on")
	aofPath := flag.String("aof", "", "file to log writes to, empty means dont save anything")
	fsync := flag.String("fsync", "everysec", "when to force the log to disk: always, everysec or no")
	flag.Parse()

	mode, err := aof.ParseSyncMode(*fsync)
	if err != nil {
		log.Fatal(err)
	}

	db := store.New()
	var l *aof.Log
	if *aofPath != "" {
		start := time.Now()
		var loaded aof.Loaded
		if l, loaded, err = aof.Open(*aofPath, mode, db.Restorer()); err != nil {
			log.Fatal("cant open the log: ", err)
		}
		if loaded.Cut > 0 {
			log.Printf("last record was not complete, removed %d bytes", loaded.Cut)
		}
		log.Printf("loaded %d changes in %v", loaded.Records, time.Since(start).Round(time.Millisecond))
	}

	s, err := server.Listen(net.JoinHostPort(*host, strconv.Itoa(*port)), db, l)
	if err != nil {
		log.Fatal(err)
	}
	log.Println("listening on", s.Addr())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	go s.Serve()

	var failed error
	select {
	case <-ctx.Done():
	case failed = <-s.Failed():
		log.Println("log write failed:", failed)
	}
	stop() // second ctrl+c kills it right away

	log.Println("shutting down")
	if err := s.Close(); err != nil {
		log.Fatal(err)
	}
	if failed != nil {
		os.Exit(1)
	}
}
