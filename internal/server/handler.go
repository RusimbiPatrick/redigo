package server

import (
	"bufio"
	"io"
	"log"
	"net"
	"sync"

	"github.com/RusimbiPatrick/redigo/internal/command"
	"github.com/RusimbiPatrick/redigo/internal/protocol"
	"github.com/RusimbiPatrick/redigo/internal/storage"
)

// Server is a TCP server that speaks the RESP protocol.
type Server struct {
	store *storage.Engine
	reg   *command.Registry
	mu    sync.Mutex
	conns map[net.Conn]struct{}
	wg    sync.WaitGroup
}

// NewServer creates a new server with all built-in commands registered.
func NewServer() *Server {
	eng := storage.NewEngine()
	s := &Server{
		store: eng,
		reg:   command.NewRegistry(),
	}
	command.Builtin(s.reg, eng)
	return s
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
			if _, werr := conn.Write(protocol.Error(err.Error())); werr != nil {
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
	c := s.reg.Get(cmd)
	if c == nil {
		return protocol.Error("ERR unknown command '" + cmd + "'")
	}
	if !command.CheckArity(c, args) {
		return command.ArityError(c)
	}
	return c.Execute(args)
}

// Commands returns the command registry (useful for introspection and docs).
func (s *Server) Commands() *command.Registry {
	return s.reg
}
