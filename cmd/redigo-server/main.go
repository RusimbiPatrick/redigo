package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/RusimbiPatrick/redigo/internal/server"
)

const defaultPort = ":6389"

func main() {
	port := os.Getenv("REDIGO_PORT")
	if port == "" {
		port = defaultPort
	}

	listen, err := net.Listen("tcp", port)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", port, err)
	}

	srv := server.NewServer()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		log.Println("shutting down server...")
		listen.Close()
		srv.Close()
		close(done)
		log.Println("server stopped")
	}()

	log.Printf("server listening on %s", port)
	for {
		conn, err := listen.Accept()
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			log.Printf("accept error: %v", err)
			continue
		}
		go srv.HandleConn(conn)
	}

	<-done
}
