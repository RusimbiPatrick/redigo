package server

import (
	"bufio"
	"errors"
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
	store  *storage.Engine
	reg    *command.Registry
	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	closed bool
	wg     sync.WaitGroup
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
	if !s.trackConn(conn) {
		return
	}
	defer s.untrackConn(conn)

	reader := bufio.NewReaderSize(conn, 4096)
	for {
		cmd, args, err := protocol.Parse(reader)
		if err != nil {
			// EOF and closed connections are normal termination.
			if err == io.EOF || errors.Is(err, net.ErrClosed) {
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
			if !errors.Is(err, net.ErrClosed) {
				log.Printf("write error to %s: %v", conn.RemoteAddr(), err)
			}
			return
		}
	}
}

// trackConn registers conn for graceful shutdown. It returns false if the
// server is already closing, in which case conn is closed immediately.
func (s *Server) trackConn(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		conn.Close()
		return false
	}
	if s.conns == nil {
		s.conns = make(map[net.Conn]struct{})
	}
	s.conns[conn] = struct{}{}
	s.wg.Add(1)
	return true
}

func (s *Server) untrackConn(conn net.Conn) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
	conn.Close()
	s.wg.Done()
}

// Serve accepts connections on l and serves each in its own goroutine. It
// returns the accept error, typically net.ErrClosed after Close.
func (s *Server) Serve(l net.Listener) error {
	for {
		conn, err := l.Accept()
		if err != nil {
			return err
		}
		go s.HandleConn(conn)
	}
}

// Close shuts down all tracked connections and waits for their handlers to
// return, providing a graceful shutdown. It is safe to call once; subsequent
// calls are no-ops.
func (s *Server) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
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
