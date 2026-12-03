package server

import (
	"bufio"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/RusimbiPatrick/redigo/internal/protocol"
	"github.com/RusimbiPatrick/redigo/internal/storage"
)

type Server struct {
	store *storage.Engine
	mu    sync.Mutex
	conns map[net.Conn]struct{}
	wg    sync.WaitGroup
}

func NewServer() *Server {
	return &Server{
		store: storage.NewEngine(),
	}
}

// HandleConn serves a single connection. It uses a buffered reader so that
// RESP commands split across TCP reads are reassembled correctly, and it
// tracks the connection so the server can shut down gracefully.
func (s *Server) HandleConn(conn net.Conn) {
	s.trackConn(conn)
	defer s.untrackConn(conn)

	reader := bufio.NewReaderSize(conn, 4096)
	for {
		cmd, args, err := protocol.Parse(reader)
		if err != nil {
			if err == io.EOF {
				return
			}
			log.Printf("parse error from %s: %v", conn.RemoteAddr(), err)
			if _, werr := conn.Write([]byte("-ERR " + err.Error() + "\r\n")); werr != nil {
				return
			}
			continue
		}
		response := s.handleCommand(cmd, args)
		if _, err := conn.Write(response); err != nil {
			log.Printf("write error to %s: %v", conn.RemoteAddr(), err)
			return
		}
	}
}

func (s *Server) trackConn(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conns == nil {
		s.conns = make(map[net.Conn]struct{})
	}
	s.conns[conn] = struct{}{}
	s.wg.Add(1)
}

func (s *Server) untrackConn(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, conn)
	conn.Close()
	s.wg.Done()
}

// Close shuts down all tracked connections and waits for their handlers to
// return, providing a graceful shutdown.
func (s *Server) Close() {
	s.mu.Lock()
	conns := make([]net.Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()

	for _, c := range conns {
		c.Close()
	}
	s.wg.Wait()
}

func (s *Server) handleCommand(cmd string, args []string) []byte {
	switch cmd {
	case "PING":
		return []byte("+PONG\r\n")
	case "SET":
		if len(args) < 2 {
			return []byte("-ERR wrong number of arguments for 'set' command\r\n")
		}
		key, value := args[0], args[1]
		if len(args) >= 4 && strings.ToUpper(args[2]) == "EX" {
			secs, err := strconv.Atoi(args[3])
			if err != nil || secs <= 0 {
				return []byte("-ERR invalid expire time\r\n")
			}
			return s.store.SetEx(key, value, time.Duration(secs)*time.Second)
		}
		return s.store.Set(key, value)
	case "GET":
		if len(args) < 1 {
			return []byte("-ERR wrong number of arguments for 'get' command\r\n")
		}
		return s.store.Get(args[0])
	default:
		return []byte("-ERR unknown command\r\n")
	}
}
