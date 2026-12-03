package command

import (
	"testing"

	"github.com/RusimbiPatrick/redigo/internal/protocol"
	"github.com/RusimbiPatrick/redigo/internal/storage"
)

func TestRegistryRegisterGet(t *testing.T) {
	reg := NewRegistry()

	cmd := &baseCommand{
		name:        "TESTCMD",
		arity:       0,
		description: "a test command",
		handler: func(args []string) []byte {
			return protocol.SimpleString("OK")
		},
	}
	reg.Register(cmd)

	if got := reg.Get("TESTCMD"); got == nil {
		t.Fatal("expected to get registered command")
	} else if got.Name() != "TESTCMD" {
		t.Fatalf("expected TESTCMD, got %s", got.Name())
	}

	if got := reg.Get("UNKNOWN"); got != nil {
		t.Fatal("expected nil for unknown command")
	}
}

func TestRegistryDuplicatePanics(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&baseCommand{
		name:  "DUP",
		arity: 0,
		handler: func(args []string) []byte {
			return protocol.SimpleString("OK")
		},
	})

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on duplicate registration")
		}
	}()
	reg.Register(&baseCommand{
		name:  "DUP",
		arity: 0,
		handler: func(args []string) []byte {
			return protocol.SimpleString("OK")
		},
	})
}

func TestCheckArity(t *testing.T) {
	// Redis convention: arity counts the command name itself.
	// arity 3 == command + 2 arguments.
	cmd := &baseCommand{name: "FIXED", arity: 3}
	if !CheckArity(cmd, []string{"a", "b"}) {
		t.Fatal("expected arity match for 2 args")
	}
	if CheckArity(cmd, []string{"a"}) {
		t.Fatal("expected arity mismatch for 1 arg")
	}
	if CheckArity(cmd, []string{"a", "b", "c"}) {
		t.Fatal("expected arity mismatch for 3 args")
	}

	// arity -2 == command + at least 1 argument.
	varCmd := &baseCommand{name: "VAR", arity: -2}
	if !CheckArity(varCmd, []string{"a"}) {
		t.Fatal("expected arity match for 1 arg (min)")
	}
	if !CheckArity(varCmd, []string{"a", "b"}) {
		t.Fatal("expected arity match for 2 args (min)")
	}
	if CheckArity(varCmd, []string{}) {
		t.Fatal("expected arity mismatch for 0 args (min 1)")
	}

	// arity -1 == command only, i.e. zero or more arguments.
	anyCmd := &baseCommand{name: "ANY", arity: -1}
	if !CheckArity(anyCmd, nil) {
		t.Fatal("expected arity match for 0 args")
	}
	if !CheckArity(anyCmd, []string{"a", "b"}) {
		t.Fatal("expected arity match for 2 args")
	}
}

func TestBuiltinEngineSatisfiesInterface(t *testing.T) {
	eng := storage.NewEngine()
	var _ Engine = eng
}
