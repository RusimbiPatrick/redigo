package command

import (
	"time"

	"github.com/RusimbiPatrick/redigo/internal/protocol"
	"github.com/RusimbiPatrick/redigo/internal/storage"
)

// Command is the interface every Redis-compatible command implements.
// Commands are stateless and receive the storage engine plus their
// arguments, returning a RESP-formatted response.
type Command interface {
	// Name returns the command name (uppercase, e.g. "GET").
	Name() string
	// Arity returns the number of arguments the command accepts.
	// Positive values are exact counts. Negative values mean at least
	// abs(Arity) arguments (e.g. -2 means "at least 2").
	Arity() int
	// Execute runs the command and returns a RESP response.
	Execute(args []string) []byte
	// Description returns human-readable documentation for the command.
	Description() string
}

// HandlerFunc adapts a plain function into a Command.
type HandlerFunc func(args []string) []byte

type baseCommand struct {
	name        string
	arity       int
	description string
	handler     HandlerFunc
}

func (c *baseCommand) Name() string { return c.name }
func (c *baseCommand) Arity() int   { return c.arity }
func (c *baseCommand) Execute(args []string) []byte {
	return c.handler(args)
}
func (c *baseCommand) Description() string { return c.description }

// Registry holds all known commands and dispatches to them.
type Registry struct {
	commands map[string]Command
}

// NewRegistry creates an empty command registry.
func NewRegistry() *Registry {
	return &Registry{
		commands: make(map[string]Command),
	}
}

// Register adds a command to the registry. It panics if a command with
// the same name is already registered.
func (r *Registry) Register(cmd Command) {
	if _, exists := r.commands[cmd.Name()]; exists {
		panic("command already registered: " + cmd.Name())
	}
	r.commands[cmd.Name()] = cmd
}

// Get returns the command with the given name, or nil if unknown.
func (r *Registry) Get(name string) Command {
	return r.commands[name]
}

// Names returns all registered command names.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.commands))
	for name := range r.commands {
		names = append(names, name)
	}
	return names
}

// CheckArity validates that args matches the command's arity.
func CheckArity(cmd Command, args []string) bool {
	arity := cmd.Arity()
	if arity >= 0 {
		return len(args) == arity
	}
	return len(args) >= -arity
}

// ArityError builds a standard Redis wrong-argument error.
func ArityError(cmd Command) []byte {
	return protocol.Error("wrong number of arguments for '" + cmd.Name() + "' command")
}

// Engine is the storage backend used by commands.
type Engine interface {
	Set(key, value string) []byte
	SetEx(key, value string, d time.Duration) []byte
	Get(key string) (any, storage.DataType, bool, error)
	Del(keys ...string) int
	Exists(keys ...string) int
	Expire(key string, seconds int) bool
	TTL(key string) int
	Incr(key string) (int64, error)
	Decr(key string) (int64, error)
	IncrBy(key string, delta int64) (int64, error)
	DecrBy(key string, delta int64) (int64, error)
	Append(key, value string) (int, error)
	StrLen(key string) int
	Type(key string) storage.DataType
	Keys(pattern string) []string
	FlushDB() int
	DBSize() int
	RandomKey() string
	Persist(key string) bool
	SetRaw(key, value string, dt storage.DataType) []byte
	HSet(key string, fields map[string]string) int
	HGet(key, field string) (string, bool)
	HGetAll(key string) map[string]string
	HDel(key string, fields ...string) int
	HExists(key, field string) bool
}
