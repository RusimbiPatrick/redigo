# RediGo Command Reference

RediGo is a Redis-compatible in-memory datastore written in Go. It speaks the
RESP (Redis Serialisation Protocol) over TCP and aims for compatibility with
`redis-cli` and standard Redis client libraries.

## How commands are dispatched

The server uses a command registry pattern (`internal/command/registry.go`).
Each command implements the `Command` interface:

```go
type Command interface {
    Name() string
    // Redis arity: counts the command name itself. Exact when >= 0,
    // minimum when negative (e.g. -3 means "at least 3 tokens").
    Arity() int
    Execute(args []string) []byte
    Description() string
}
```

Built-in commands are registered in `internal/command/builtin.go`. New commands
can be added without touching the server loop:

```go
reg.Register(myCommand)
```

## Response types

All responses are RESP-formatted:

| Type       | Prefix | Example             |
|------------|--------|---------------------|
| Simple String | `+`    | `+OK\r\n`           |
| Error        | `-`    | `-ERR message\r\n`  |
| Bulk String  | `$`    | `$6\r\nfoobar\r\n`  |
| Null         | `$`    | `$-1\r\n`           |
| Integer      | `:`    | `:1\r\n`            |
| Array        | `*`    | `*2\r\n$3\r\nfoo\r\n$3\r\nbar\r\n` |

---

## String commands

### SET

```
SET key value [EX seconds]
```

Set `key` to hold the string `value`. If `EX` is provided, the key expires
after `seconds` seconds.

Returns: `+OK\r\n`

### GET

```
GET key
```

Get the string value of `key`.

Returns: bulk string, or `$-1\r\n` if the key does not exist.

### DEL

```
DEL key [key ...]
```

Delete one or more keys.

Returns: integer count of keys deleted.

### UNLINK

```
UNLINK key [key ...]
```

Alias for `DEL`.

### EXISTS

```
EXISTS key [key ...]
```

Return the number of keys that exist among the given keys.

Returns: integer count.

### EXPIRE

```
EXPIRE key seconds
```

Set a timeout on `key` in seconds. After the timeout, the key is
automatically deleted. Returns 1 if the timeout was set, 0 if the key does
not exist. A non-positive timeout deletes the key immediately (Redis
semantics).

### TTL

```
TTL key
```

Return the remaining time to live for `key` in seconds.

- `-2`: key does not exist
- `-1`: key exists but has no expiry
- `>= 0`: seconds remaining

### PERSIST

```
PERSIST key
```

Remove the TTL from `key`. Returns 1 if the TTL was removed, 0 otherwise.

### INCR

```
INCR key
```

Increment the integer value of `key` by 1. If `key` does not exist, it is
set to 0 before incrementing. The result is stored as a string, so `GET` and
`TYPE` continue to report a string (Redis semantics).

Returns: integer value after increment.

### DECR

```
DECR key
```

Decrement the integer value of `key` by 1.

Returns: integer value after decrement.

### INCRBY

```
INCRBY key increment
```

Increment `key` by `increment`.

Returns: integer value after increment.

### DECRBY

```
DECRBY key decrement
```

Decrement `key` by `decrement`.

Returns: integer value after decrement.

### APPEND

```
APPEND key value
```

Append `value` to the string at `key`. If `key` does not exist, it is
created as an empty string before appending.

Returns: integer length of the string after append.

### STRLEN

```
STRLEN key
```

Return the byte length of the string value at `key`.

- `0`: key does not exist
- `>= 0`: byte length
- `WRONGTYPE` error if the value is not a string

### TYPE

```
TYPE key
```

Return the type of the value at `key`: `string`, `hash`, `json`, or `none`.
Integer values created by `INCR`/`DECR` are stored as strings, so `TYPE`
returns `string` for them (Redis semantics).

---

## Hash commands

### HSET

```
HSET key field value [field value ...]
```

Set the specified fields in the hash stored at `key`.

Returns: integer number of new fields added.

### HGET

```
HGET key field
```

Get the value of `field` in the hash stored at `key`.

Returns: bulk string, or `$-1\r\n` if the field or key does not exist.

### HGETALL

```
HGETALL key
```

Return all fields and values of the hash stored at `key`.

Returns: array of `[field, value, ...]`.

### HDEL

```
HDEL key field [field ...]
```

Delete one or more fields from the hash stored at `key`.

Returns: integer number of fields removed.

### HEXISTS

```
HEXISTS key field
```

Return 1 if `field` exists in the hash stored at `key`, 0 otherwise.

---

## Key-space commands

### KEYS

```
KEYS pattern
```

Return all keys matching the given glob-style pattern. Supports `*`, `?`,
and `[...]` character classes.

Returns: array of matching keys.

### FLUSHDB

```
FLUSHDB
```

Remove all keys from the store.

Returns: integer number of keys deleted.

### FLUSHALL

```
FLUSHALL
```

Alias for `FLUSHDB`.

### DBSIZE

```
DBSIZE
```

Return the number of keys in the store.

Returns: integer count.

### RANDOMKEY

```
RANDOMKEY
```

Return a random key from the store.

Returns: bulk string, or `$-1\r\n` if the store is empty.

---

## JSON commands

RediGo supports JSON documents stored as string values, with path-based
access using a JSONPath-like syntax.

### Path syntax

| Path          | Meaning                        |
|---------------|--------------------------------|
| `.` or `$`    | Root document                  |
| `.foo`        | Object member `foo`            |
| `.foo.bar`    | Nested object member           |
| `[0]`         | Array element at index 0       |
| `.foo[0].bar` | Mixed access                   |

### JSON.SET

```
JSON.SET key path value
```

Set the JSON `value` at `path` in the document stored at `key`. If the key
does not exist, it is created (only valid when `path` is root `.`).

Returns: `+OK\r\n`

**Example:**

```
JSON.SET user . '{"name":"John","age":30}'
JSON.SET user .name "Jane"
JSON.GET user .name   # "Jane"
```

### JSON.GET

```
JSON.GET key path
```

Get the JSON value at `path` from the document stored at `key`.

Returns: bulk string containing the JSON-encoded value, or `$-1\r\n`.

### JSON.DEL

```
JSON.DEL key path
```

Delete the value at `path` in the JSON document stored at `key`. Deleting
the root path (`.`) removes the key entirely (RedisJSON semantics).

Returns: integer 1 if deleted, 0 if path not found.

### JSON.TYPE

```
JSON.TYPE key path
```

Return the type of the JSON value at `path`: `object`, `array`, `string`,
`number`, `boolean`, or `null`.

---

## Server commands

### PING

```
PING [message]
```

Return `PONG`, or `message` if provided.

### ECHO

```
ECHO message
```

Return `message`.

### INFO

```
INFO [section]
```

Return server information. Sections: `server`, `keyspace`.

---

## Examples

Using `telnet`:

```bash
$ telnet localhost 6389
SET mykey "hello world"
+OK
GET mykey
$11
hello world
INCR counter
:1
INCR counter
:2
HSET user:1 name Alice age 30
:2
HGETALL user:1
*4
$4
name
$5
Alice
$3
age
$2
30
JSON.SET profile . '{"tags":["go","redis"]}'
+OK
JSON.GET profile .tags
$9
["go","redis"]
DEL mykey
:1
```

## Persistence

RediGo currently persists data in memory only. RDB and AOF persistence are
planned (see `internal/persistence/`).

## TTL expiration

Expired keys are evicted by a background checker running every second
(`internal/storage/ttl.go`). Keys are also checked lazily on `GET`.
