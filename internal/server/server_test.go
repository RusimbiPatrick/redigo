package server

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// respError represents a RESP error response.
type respError string

func (e respError) Error() string { return string(e) }

// testClient is a minimal RESP client used by integration tests.
type testClient struct {
	conn net.Conn
	r    *bufio.Reader
}

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := NewServer()
	go srv.Serve(l)
	t.Cleanup(func() {
		l.Close()
		srv.Close()
	})
	return srv, l.Addr().String()
}

func dialTest(t *testing.T, addr string) *testClient {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return &testClient{conn: conn, r: bufio.NewReader(conn)}
}

// do sends a command as a RESP array and reads one response.
func (c *testClient) do(t *testing.T, args ...string) any {
	t.Helper()
	var b strings.Builder
	b.WriteString("*" + strconv.Itoa(len(args)) + "\r\n")
	for _, a := range args {
		b.WriteString("$" + strconv.Itoa(len(a)) + "\r\n" + a + "\r\n")
	}
	if _, err := c.conn.Write([]byte(b.String())); err != nil {
		t.Fatalf("write: %v", err)
	}
	return c.read(t)
}

// read reads and decodes a single RESP value.
func (c *testClient) read(t *testing.T) any {
	t.Helper()
	line, err := c.r.ReadString('\n')
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	line = strings.TrimSuffix(line, "\r\n")
	if line == "" {
		t.Fatal("empty response line")
	}
	switch line[0] {
	case '+':
		return line[1:]
	case '-':
		return respError(line[1:])
	case ':':
		n, err := strconv.ParseInt(line[1:], 10, 64)
		if err != nil {
			t.Fatalf("bad integer %q: %v", line, err)
		}
		return n
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			t.Fatalf("bad bulk length %q: %v", line, err)
		}
		if n < 0 {
			return nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(c.r, buf); err != nil {
			t.Fatalf("read bulk: %v", err)
		}
		return string(buf[:n])
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			t.Fatalf("bad array length %q: %v", line, err)
		}
		if n < 0 {
			return nil
		}
		arr := make([]any, n)
		for i := range arr {
			arr[i] = c.read(t)
		}
		return arr
	default:
		t.Fatalf("unknown RESP type: %q", line)
		return nil
	}
}

func mustString(t *testing.T, got any, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("expected %q, got %#v", want, got)
	}
}

func mustInt(t *testing.T, got any, want int64) {
	t.Helper()
	if got != want {
		t.Fatalf("expected %d, got %#v", want, got)
	}
}

func mustError(t *testing.T, got any) {
	t.Helper()
	if _, ok := got.(respError); !ok {
		t.Fatalf("expected an error, got %#v", got)
	}
}

func TestIntegrationPing(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustString(t, c.do(t, "PING"), "PONG")
	mustString(t, c.do(t, "PING", "hello"), "hello")
	mustError(t, c.do(t, "PING", "a", "b"))
}

func TestIntegrationSetGet(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustString(t, c.do(t, "SET", "foo", "bar"), "OK")
	mustString(t, c.do(t, "GET", "foo"), "bar")
	if got := c.do(t, "GET", "missing"); got != nil {
		t.Fatalf("expected nil for missing key, got %#v", got)
	}

	// Empty string must round-trip as $0, not as null.
	mustString(t, c.do(t, "SET", "empty", ""), "OK")
	mustString(t, c.do(t, "GET", "empty"), "")
}

func TestIntegrationSetOptions(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustString(t, c.do(t, "SET", "k", "v", "EX", "100"), "OK")
	if ttl := c.do(t, "TTL", "k"); ttl.(int64) <= 0 {
		t.Fatalf("expected positive TTL, got %#v", ttl)
	}

	// Malformed options must be rejected, not silently ignored.
	mustError(t, c.do(t, "SET", "k", "v", "EX"))
	mustError(t, c.do(t, "SET", "k", "v", "BOGUS"))
	mustError(t, c.do(t, "SET", "k", "v", "EX", "0"))
}

func TestIntegrationIncrThenGet(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustInt(t, c.do(t, "INCR", "n"), 1)
	mustInt(t, c.do(t, "INCR", "n"), 2)
	mustInt(t, c.do(t, "DECR", "n"), 1)
	mustInt(t, c.do(t, "INCRBY", "n", "10"), 11)
	mustInt(t, c.do(t, "DECRBY", "n", "1"), 10)

	// GET and TYPE must still see a string after INCR (Redis semantics).
	mustString(t, c.do(t, "GET", "n"), "10")
	mustString(t, c.do(t, "TYPE", "n"), "string")
}

func TestIntegrationIncrWrongType(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustString(t, c.do(t, "SET", "s", "hello"), "OK")
	mustError(t, c.do(t, "INCR", "s"))
}

func TestIntegrationDelExists(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	c.do(t, "SET", "a", "1")
	c.do(t, "SET", "b", "2")
	c.do(t, "SET", "c", "3")

	mustInt(t, c.do(t, "EXISTS", "a", "b", "missing"), 2)
	mustInt(t, c.do(t, "DEL", "a", "b"), 2)
	mustInt(t, c.do(t, "EXISTS", "a", "b", "c"), 1)
}

func TestIntegrationExpire(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	c.do(t, "SET", "k", "v")
	mustInt(t, c.do(t, "TTL", "k"), -1)
	mustInt(t, c.do(t, "EXPIRE", "k", "100"), 1)
	if ttl := c.do(t, "TTL", "k").(int64); ttl <= 0 || ttl > 100 {
		t.Fatalf("unexpected TTL: %d", ttl)
	}
	mustInt(t, c.do(t, "PERSIST", "k"), 1)
	mustInt(t, c.do(t, "TTL", "k"), -1)
	mustInt(t, c.do(t, "EXPIRE", "missing", "10"), 0)
	mustInt(t, c.do(t, "TTL", "missing"), -2)

	// EXPIRE with a non-positive value deletes the key (Redis semantics).
	mustInt(t, c.do(t, "EXPIRE", "k", "0"), 1)
	mustInt(t, c.do(t, "EXISTS", "k"), 0)
}

func TestIntegrationStringOps(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustInt(t, c.do(t, "APPEND", "s", "hello"), 5)
	mustInt(t, c.do(t, "APPEND", "s", " world"), 11)
	mustInt(t, c.do(t, "STRLEN", "s"), 11)
	mustInt(t, c.do(t, "STRLEN", "missing"), 0)
}

func TestIntegrationKeys(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	c.do(t, "SET", "user:1", "a")
	c.do(t, "SET", "user:2", "b")
	c.do(t, "SET", "session:1", "c")

	got := c.do(t, "KEYS", "user:*")
	arr, ok := got.([]any)
	if !ok || len(arr) != 2 {
		t.Fatalf("expected 2 user keys, got %#v", got)
	}

	all := c.do(t, "KEYS", "*")
	if arr, ok := all.([]any); !ok || len(arr) != 3 {
		t.Fatalf("expected 3 keys, got %#v", all)
	}
}

func TestIntegrationHashes(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustInt(t, c.do(t, "HSET", "user", "name", "Alice", "age", "30"), 2)
	mustInt(t, c.do(t, "HSET", "user", "name", "Bob"), 0)
	mustString(t, c.do(t, "HGET", "user", "name"), "Bob")
	if got := c.do(t, "HGET", "user", "missing"); got != nil {
		t.Fatalf("expected nil, got %#v", got)
	}
	mustInt(t, c.do(t, "HEXISTS", "user", "age"), 1)
	mustInt(t, c.do(t, "HEXISTS", "user", "nope"), 0)

	all, ok := c.do(t, "HGETALL", "user").([]any)
	if !ok || len(all) != 4 {
		t.Fatalf("expected 4 elements, got %#v", all)
	}

	mustInt(t, c.do(t, "HDEL", "user", "age"), 1)
	mustInt(t, c.do(t, "HEXISTS", "user", "age"), 0)

	// Odd field/value count must be rejected.
	mustError(t, c.do(t, "HSET", "user", "name", "Alice", "age"))
}

func TestIntegrationJSON(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustString(t, c.do(t, "JSON.SET", "doc", ".", `{"name":"John","age":30,"tags":["go","redis"]}`), "OK")
	mustString(t, c.do(t, "JSON.GET", "doc", ".name"), `"John"`)
	mustString(t, c.do(t, "JSON.GET", "doc", ".age"), `30`)
	mustString(t, c.do(t, "JSON.GET", "doc", ".tags[0]"), `"go"`)

	mustString(t, c.do(t, "JSON.TYPE", "doc", "."), "object")
	mustString(t, c.do(t, "JSON.TYPE", "doc", ".name"), "string")
	mustString(t, c.do(t, "JSON.TYPE", "doc", ".age"), "number")
	mustString(t, c.do(t, "JSON.TYPE", "doc", ".tags"), "array")

	// Update a nested field.
	mustString(t, c.do(t, "JSON.SET", "doc", ".age", "31"), "OK")
	mustString(t, c.do(t, "JSON.GET", "doc", ".age"), `31`)

	// Delete a nested field.
	mustInt(t, c.do(t, "JSON.DEL", "doc", ".age"), 1)
	mustString(t, c.do(t, "JSON.TYPE", "doc", ".age"), "null")

	// Deleting an array element shifts the remaining elements.
	mustInt(t, c.do(t, "JSON.DEL", "doc", ".tags[0]"), 1)
	mustString(t, c.do(t, "JSON.GET", "doc", ".tags"), `["redis"]`)

	// JSON.GET on a missing key returns null.
	if got := c.do(t, "JSON.GET", "nope", "."); got != nil {
		t.Fatalf("expected nil, got %#v", got)
	}

	// JSON.SET on a missing key with a non-root path is an error.
	mustError(t, c.do(t, "JSON.SET", "nope", ".name", `"x"`))
}

func TestIntegrationJSONDelRoot(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	c.do(t, "JSON.SET", "doc", ".", `{"a":1}`)
	// Deleting the root removes the key entirely (RedisJSON semantics).
	mustInt(t, c.do(t, "JSON.DEL", "doc", "."), 1)
	mustInt(t, c.do(t, "EXISTS", "doc"), 0)
	if got := c.do(t, "JSON.GET", "doc", "."); got != nil {
		t.Fatalf("expected nil, got %#v", got)
	}
}

func TestIntegrationHashWrongType(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	c.do(t, "SET", "str", "value")
	mustError(t, c.do(t, "HSET", "str", "f", "v"))
	mustError(t, c.do(t, "HGET", "str", "f"))
	mustError(t, c.do(t, "HGETALL", "str"))
	mustError(t, c.do(t, "HDEL", "str", "f"))
	mustError(t, c.do(t, "HEXISTS", "str", "f"))

	c.do(t, "HSET", "hash", "f", "v")
	mustError(t, c.do(t, "GET", "hash"))
	mustError(t, c.do(t, "INCR", "hash"))
	mustError(t, c.do(t, "APPEND", "hash", "x"))
	mustError(t, c.do(t, "STRLEN", "hash"))
}

func TestIntegrationUnknownCommand(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustError(t, c.do(t, "NOPE"))
}

func TestIntegrationWrongArity(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	mustError(t, c.do(t, "GET"))
	mustError(t, c.do(t, "SET", "onlykey"))
	mustError(t, c.do(t, "EXPIRE", "k"))
	mustError(t, c.do(t, "HGET", "k"))
}

func TestIntegrationInlineCommand(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	// telnet-style inline command
	if _, err := c.conn.Write([]byte("PING\r\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	mustString(t, c.read(t), "PONG")
}

func TestIntegrationSplitCommand(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	// Send one RESP command across two TCP writes; the buffered reader must
	// reassemble it.
	if _, err := c.conn.Write([]byte("*3\r\n$3\r\nSET\r\n$3\r\nfoo\r\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := c.conn.Write([]byte("$3\r\nbar\r\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	mustString(t, c.read(t), "OK")
	mustString(t, c.do(t, "GET", "foo"), "bar")
}

func TestIntegrationPipelinedCommands(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	// Two commands in a single write must both be processed.
	payload := "*1\r\n$4\r\nPING\r\n*2\r\n$3\r\nGET\r\n$3\r\nfoo\r\n"
	if _, err := c.conn.Write([]byte(payload)); err != nil {
		t.Fatalf("write: %v", err)
	}
	mustString(t, c.read(t), "PONG")
	if got := c.read(t); got != nil {
		t.Fatalf("expected nil for missing key, got %#v", got)
	}
}

func TestIntegrationConcurrentClients(t *testing.T) {
	_, addr := newTestServer(t)

	const clients = 16
	errs := make(chan error, clients)
	for i := 0; i < clients; i++ {
		go func(i int) {
			conn, err := net.Dial("tcp", addr)
			if err != nil {
				errs <- err
				return
			}
			defer conn.Close()
			c := &testClient{conn: conn, r: bufio.NewReader(conn)}
			key := fmt.Sprintf("key:%d", i)
			c.do(t, "SET", key, "value")
			got := c.do(t, "GET", key)
			if got != "value" {
				errs <- fmt.Errorf("client %d: expected value, got %#v", i, got)
				return
			}
			errs <- nil
		}(i)
	}
	for i := 0; i < clients; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}

func TestIntegrationFlushDB(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	c.do(t, "SET", "a", "1")
	c.do(t, "SET", "b", "2")
	mustInt(t, c.do(t, "DBSIZE"), 2)
	mustInt(t, c.do(t, "FLUSHDB"), 2)
	mustInt(t, c.do(t, "DBSIZE"), 0)
}

func TestIntegrationRandomKey(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	if got := c.do(t, "RANDOMKEY"); got != nil {
		t.Fatalf("expected nil on empty db, got %#v", got)
	}
	c.do(t, "SET", "only", "1")
	mustString(t, c.do(t, "RANDOMKEY"), "only")
}

func TestIntegrationINFO(t *testing.T) {
	_, addr := newTestServer(t)
	c := dialTest(t, addr)

	c.do(t, "SET", "a", "1")
	info := c.do(t, "INFO")
	s, ok := info.(string)
	if !ok {
		t.Fatalf("expected string, got %#v", info)
	}
	if !strings.Contains(s, "redis_version") {
		t.Fatalf("expected version info, got %q", s)
	}
	if !strings.Contains(s, "db0:keys=1") {
		t.Fatalf("expected keyspace info, got %q", s)
	}
}
