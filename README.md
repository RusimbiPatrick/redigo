# RediGo - Redis Clone in Go

A Redis-compatible in-memory datastore implementation in Go, supporting core
data structures, the RESP protocol, TTL expiration, JSON path access, and
graceful shutdown.

## Features

| Area | Description |
|------|-------------|
| **Protocol** | RESP (Redis Serialisation Protocol) over TCP |
| **Commands** | 35+ Redis-compatible commands (strings, hashes, keys, JSON, server) |
| **Data Types** | string, hash, int, JSON |
| **JSON** | `JSON.SET` / `JSON.GET` / `JSON.DEL` / `JSON.TYPE` with JSONPath |
| **TTL** | Heap-based background expiration + lazy eviction on read |
| **Concurrency** | Fine-grained RW mutex, connection tracking, graceful shutdown |
| **Extensibility** | Command registry pattern — add commands without touching the server loop |

## Quick Start

```bash
# Build
make build

# Run (defaults to :6389, or set REDIGO_PORT)
./redigo

# Connect with redis-cli
redis-cli -p 6389 PING
# PONG

# Or telnet
telnet localhost 6389
```

## Supported Commands

| Command       | Example                          | Description                          |
|---------------|----------------------------------|--------------------------------------|
| PING          | PING [msg]                       | Server liveness check                |
| ECHO          | ECHO msg                         | Echo a message                       |
| SET           | SET key value [EX seconds]       | Store string value with optional TTL |
| GET           | GET key                          | Retrieve string value                |
| DEL           | DEL key [key ...]                | Delete one or more keys              |
| UNLINK        | UNLINK key [key ...]             | Alias for DEL                        |
| EXISTS        | EXISTS key [key ...]             | Count existing keys                  |
| EXPIRE        | EXPIRE key seconds               | Set key TTL in seconds               |
| TTL           | TTL key                          | Get remaining TTL in seconds         |
| PERSIST       | PERSIST key                      | Remove key TTL                       |
| INCR          | INCR key                         | Increment integer by 1               |
| DECR          | DECR key                         | Decrement integer by 1               |
| INCRBY        | INCRBY key n                     | Increment integer by n               |
| DECRBY        | DECRBY key n                     | Decrement integer by n               |
| APPEND        | APPEND key value                 | Append to string value               |
| STRLEN        | STRLEN key                       | String byte length                   |
| TYPE          | TYPE key                         | Get value type                       |
| KEYS          | KEYS pattern                     | List keys matching glob pattern      |
| FLUSHDB       | FLUSHDB                          | Remove all keys                      |
| FLUSHALL      | FLUSHALL                         | Alias for FLUSHDB                    |
| DBSIZE        | DBSIZE                           | Count keys in store                  |
| RANDOMKEY     | RANDOMKEY                        | Return a random key                  |
| HSET          | HSET key f v [f v ...]           | Set hash fields                      |
| HGET          | HGET key field                   | Get hash field value                 |
| HGETALL       | HGETALL key                      | Get all hash fields+values           |
| HDEL          | HDEL key field [field ...]       | Delete hash fields                   |
| HEXISTS       | HEXISTS key field                | Check hash field existence           |
| JSON.SET      | JSON.SET key path value          | Set JSON at path                     |
| JSON.GET      | JSON.GET key path                | Get JSON at path                     |
| JSON.DEL      | JSON.DEL key path                | Delete JSON at path                  |
| JSON.TYPE     | JSON.TYPE key path               | Get JSON type at path                |
| INFO          | INFO [section]                   | Server information                   |

Full command documentation: [`docs/commands.md`](docs/commands.md)

## Architecture

```
cmd/redigo-server/   # Entry point: signal handling, graceful shutdown
internal/
  server/            # TCP server, connection tracking, RESP loop
  command/           # Command registry + built-in commands
  protocol/          # RESP parsing and response formatting
  storage/           # In-memory engine, TTL heap, data types
  json/              # JSONPath parsing and manipulation
  persistence/       # RDB/AOF stubs (planned)
  pubsub/            # Pub/Sub stubs (planned)
  replication/       # Replication stubs (planned)
config/              # Configuration loading
```

### Design decisions

- **Command registry**: Commands implement the `Command` interface and are
  registered at startup. The server loop never changes when adding commands.
- **Streaming RESP parser**: Each connection gets a `bufio.Reader`, so commands
  split across TCP reads are reassembled correctly.
- **Connection tracking**: The server tracks all active connections in a
  `sync.WaitGroup` so `SIGINT`/`SIGTERM` triggers graceful shutdown.
- **TTL heap**: A min-heap of expiry times drives a background eviction
  goroutine (1s interval). Stale heap entries are guarded against key
  overwrites.
- **No external dependencies**: Only the Go standard library is used.

## Building

```bash
make build          # build redigo binary
make run            # build and run
make test           # run all tests
make clean          # remove build artifacts
make release        # cross-platform builds (linux, darwin)
```

## Configuration

| Env var     | Default   | Description        |
|-------------|-----------|--------------------|
| REDIGO_PORT | :6389     | TCP listen address |

## Contributing

1. Fork the repo
2. Create a feature branch
3. Add tests for new functionality
4. Ensure `gofmt -l .`, `go vet ./...`, and `go test ./...` pass
5. Open a pull request

## License

MIT
