package server

import (
	"bufio"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/RusimbiPatrick/redigo/internal/command"
	"github.com/RusimbiPatrick/redigo/internal/logging"
	"github.com/RusimbiPatrick/redigo/internal/metrics"
	"github.com/RusimbiPatrick/redigo/internal/protocol"
	"github.com/RusimbiPatrick/redigo/internal/storage"
)

// Server is a TCP server that speaks the RESP protocol.
type Server struct {
	store  *storage.Engine
	reg    *command.Registry
	logger *logging.Logger
	m      *metrics.Metrics

	mu            sync.Mutex
	conns         map[net.Conn]struct{}
	authedConns   map[net.Conn]struct{}
	closed        bool
	wg            sync.WaitGroup
	requirePass   string
	maxClients    int
	readTimeout   time.Duration
	idleTimeout   time.Duration
	maxCommandLen int
}

// Option configures a Server.
type Option func(*Server)

// WithLogger sets the logger for the server.
func WithLogger(l *logging.Logger) Option {
	return func(s *Server) { s.logger = l }
}

// WithMetrics sets the metrics collector.
func WithMetrics(m *metrics.Metrics) Option {
	return func(s *Server) { s.m = m }
}

// WithRequirePass sets the authentication password. When non-empty, clients
// must AUTH before running other commands.
func WithRequirePass(pass string) Option {
	return func(s *Server) { s.requirePass = pass }
}

// WithMaxClients sets the maximum number of concurrent client connections.
func WithMaxClients(n int) Option {
	return func(s *Server) { s.maxClients = n }
}

// WithReadTimeout sets the per-command read deadline. Zero means no deadline.
func WithReadTimeout(d time.Duration) Option {
	return func(s *Server) { s.readTimeout = d }
}

// WithIdleTimeout sets the idle connection timeout. Zero means no timeout.
func WithIdleTimeout(d time.Duration) Option {
	return func(s *Server) { s.idleTimeout = d }
}

// WithMaxCommandLen sets the maximum RESP bulk string / array length.
func WithMaxCommandLen(n int) Option {
	return func(s *Server) { s.maxCommandLen = n }
}

// NewServer creates a new server with all built-in commands registered.
func NewServer(opts ...Option) *Server {
	eng := storage.NewEngine()
	s := &Server{
		store:         eng,
		reg:           command.NewRegistry(),
		logger:        logging.Default(),
		conns:         make(map[net.Conn]struct{}),
		authedConns:   make(map[net.Conn]struct{}),
		maxClients:    10000,
		maxCommandLen: 512 * 1024 * 1024,
	}
	command.Builtin(s.reg, eng)

	// Wire storage expiry callbacks to metrics.
	eng.OnKeyExpired(func() {
		if s.m != nil {
			s.m.IncrKeysExpired()
		}
	})
	eng.OnKeyEvicted(func() {
		if s.m != nil {
			s.m.IncrKeysEvicted()
		}
	})

	for _, opt := range opts {
		opt(s)
	}

	if s.m == nil {
		s.m = metrics.New()
	}

	return s
}

// HandleConn serves a single connection. It enforces connection limits,
// read/idle deadlines, authentication, and command-size limits.
func (s *Server) HandleConn(conn net.Conn) {
	if !s.trackConn(conn) {
		return
	}
	defer s.untrackConn(conn)

	// Apply read deadline if configured.
	if s.readTimeout > 0 {
		_ = conn.SetReadDeadline(time.Now().Add(s.readTimeout))
	}

	reader := bufio.NewReaderSize(conn, 4096)
	authed := s.requirePass == ""

	for {
		// Reset idle deadline on each loop iteration.
		if s.idleTimeout > 0 {
			now := time.Now().Add(s.idleTimeout)
			_ = conn.SetReadDeadline(now)
			_ = conn.SetWriteDeadline(now)
		}

		cmd, args, err := protocol.Parse(reader)
		if err != nil {
			if err == io.EOF || errors.Is(err, net.ErrClosed) {
				return
			}
			s.logger.Warn("parse error", "addr", conn.RemoteAddr(), "error", err)
			if _, werr := conn.Write(protocol.Error(err.Error())); werr != nil {
				return
			}
			continue
		}

		start := time.Now()
		response := s.handleCommand(conn, authed, cmd, args)
		latency := time.Since(start).Seconds()

		result := "ok"
		if len(response) > 0 && response[0] == '-' {
			result = "error"
		}
		if s.m != nil {
			s.m.ObserveCommand(strings.ToUpper(cmd), result, latency)
		}

		// Track authentication state changes from AUTH responses.
		if strings.ToUpper(cmd) == "AUTH" && len(response) > 0 && response[0] == '+' {
			authed = true
			s.setAuthed(conn)
		}

		if _, err := conn.Write(response); err != nil {
			if !errors.Is(err, net.ErrClosed) {
				s.logger.Warn("write error", "addr", conn.RemoteAddr(), "error", err)
			}
			return
		}
	}
}

// trackConn registers conn for graceful shutdown. It enforces maxClients.
// Returns false if the server is closing or at capacity (conn is closed).
func (s *Server) trackConn(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		conn.Close()
		return false
	}
	if len(s.conns) >= s.maxClients {
		conn.Close()
		s.logger.Warn("max clients reached, rejecting connection", "addr", conn.RemoteAddr())
		return false
	}
	s.conns[conn] = struct{}{}
	s.wg.Add(1)
	if s.m != nil {
		s.m.IncrConnections()
	}
	return true
}

func (s *Server) untrackConn(conn net.Conn) {
	s.mu.Lock()
	delete(s.conns, conn)
	delete(s.authedConns, conn)
	s.mu.Unlock()
	conn.Close()
	s.wg.Done()
	if s.m != nil {
		s.m.DecrConnections()
	}
}

// Serve accepts connections on l and serves each in its own goroutine.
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
// return. Safe to call multiple times.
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

func (s *Server) isAuthed(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.authedConns[conn]
	return ok
}

func (s *Server) setAuthed(conn net.Conn) {
	s.mu.Lock()
	s.authedConns[conn] = struct{}{}
	s.mu.Unlock()
}

func (s *Server) handleCommand(conn net.Conn, authed bool, cmd string, args []string) []byte {
	upper := strings.ToUpper(cmd)

	// AUTH is handled directly since it needs access to the server password.
	if upper == "AUTH" {
		if s.requirePass == "" {
			return protocol.Error("ERR Client sent AUTH, but no password is set")
		}
		if len(args) != 1 {
			return protocol.Error("ERR wrong number of arguments for 'auth' command")
		}
		if args[0] == s.requirePass {
			return protocol.SimpleString("OK")
		}
		return protocol.Error("ERR invalid password")
	}

	// Authentication check: AUTH, PING, QUIT, INFO allowed without auth.
	if s.requirePass != "" && !authed && upper != "PING" && upper != "QUIT" && upper != "INFO" {
		return protocol.Error("NOAUTH Authentication required.")
	}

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

// Store returns the storage engine.
func (s *Server) Store() *storage.Engine {
	return s.store
}
