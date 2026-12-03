package protocol

import (
	"bufio"
	"strings"
	"testing"
)

func parseInput(t *testing.T, input string) (string, []string, error) {
	t.Helper()
	return Parse(bufio.NewReader(strings.NewReader(input)))
}

func TestParseInline(t *testing.T) {
	cmd, args, err := parseInput(t, "SET foo bar\r\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd != "SET" {
		t.Fatalf("expected SET, got %q", cmd)
	}
	if len(args) != 2 || args[0] != "foo" || args[1] != "bar" {
		t.Fatalf("unexpected args: %#v", args)
	}
}

func TestParseArray(t *testing.T) {
	input := "*3\r\n$3\r\nSET\r\n$3\r\nfoo\r\n$3\r\nbar\r\n"
	cmd, args, err := parseInput(t, input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd != "SET" {
		t.Fatalf("expected SET, got %q", cmd)
	}
	if len(args) != 2 || args[0] != "foo" || args[1] != "bar" {
		t.Fatalf("unexpected args: %#v", args)
	}
}

func TestParseBulkWithEmbeddedCRLF(t *testing.T) {
	// The bulk payload "a\r\nb" is 4 bytes and must not be confused with
	// the protocol terminator.
	input := "*2\r\n$3\r\nSET\r\n$4\r\na\r\nb\r\n"
	cmd, args, err := parseInput(t, input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd != "SET" {
		t.Fatalf("expected SET, got %q", cmd)
	}
	if len(args) != 1 || args[0] != "a\r\nb" {
		t.Fatalf("unexpected args: %#v", args)
	}
}

func TestParseNullBulk(t *testing.T) {
	input := "*2\r\n$3\r\nGET\r\n$-1\r\n"
	cmd, args, err := parseInput(t, input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd != "GET" {
		t.Fatalf("expected GET, got %q", cmd)
	}
	if len(args) != 1 || args[0] != "" {
		t.Fatalf("unexpected args: %#v", args)
	}
}

func TestParseEmptyLine(t *testing.T) {
	if _, _, err := parseInput(t, "\r\n"); err == nil {
		t.Fatal("expected error for empty line")
	}
}

func TestParseInvalidMultibulkLength(t *testing.T) {
	for _, input := range []string{"*-5\r\n", "*999999999\r\n"} {
		if _, _, err := parseInput(t, input); err == nil {
			t.Fatalf("expected error for %q", input)
		}
	}
}

func TestParseInvalidBulkLength(t *testing.T) {
	for _, input := range []string{
		"*1\r\n$-2\r\n",
		"*1\r\n$999999999999\r\n",
	} {
		if _, _, err := parseInput(t, input); err == nil {
			t.Fatalf("expected error for %q", input)
		}
	}
}

func TestParseSplitAcrossReads(t *testing.T) {
	// A tiny bufio buffer forces the command to span multiple underlying
	// reads, exercising the streaming parser.
	input := "*3\r\n$3\r\nSET\r\n$3\r\nfoo\r\n$3\r\nbar\r\n"
	r := bufio.NewReaderSize(strings.NewReader(input), 4)
	cmd, args, err := Parse(r)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cmd != "SET" || len(args) != 2 || args[0] != "foo" || args[1] != "bar" {
		t.Fatalf("unexpected result: %q %#v", cmd, args)
	}
}
