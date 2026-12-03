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
	cmd := &baseCommand{name: "FIXED", arity: 2}
	if !CheckArity(cmd, []string{"a", "b"}) {
		t.Fatal("expected arity match for 2 args")
	}
	if CheckArity(cmd, []string{"a"}) {
		t.Fatal("expected arity mismatch for 1 arg")
	}
	if CheckArity(cmd, []string{"a", "b", "c"}) {
		t.Fatal("expected arity mismatch for 3 args")
	}

	varCmd := &baseCommand{name: "VAR", arity: -2}
	if !CheckArity(varCmd, []string{"a", "b"}) {
		t.Fatal("expected arity match for 2 args (min)")
	}
	if !CheckArity(varCmd, []string{"a", "b", "c"}) {
		t.Fatal("expected arity match for 3 args (min)")
	}
	if CheckArity(varCmd, []string{"a"}) {
		t.Fatal("expected arity mismatch for 1 arg (min 2)")
	}
}

func TestBuiltinEngineSatisfiesInterface(t *testing.T) {
	eng := storage.NewEngine()
	var _ Engine = eng
}
