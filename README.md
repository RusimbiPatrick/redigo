# RediGo - Redis Clone in Go

A production-ready, Redis-compatible in-memory datastore written in Go.
Speaks the RESP (Redis Serialisation Protocol) over TCP, with authentication,
TLS, structured logging, Prometheus metrics, graceful shutdown, connection
limits, and Docker support.

## Features

| Area | Description |
|------|-------------|
| **Protocol** | RESP (Redis Serialisation Protocol) over TCP |
| **Commands** | 35+ Redis-compatible commands (strings, hashes, keys, JSON, server, auth) |
| **Data Types** | string, hash, JSON |
| **JSON** | `JSON.SET` / `JSON.GET` / `JSON.DEL` / `JSON.TYPE` with JSONPath |
| **TTL** | Heap-based background expiration + lazy eviction on read |
| **Auth** | `AUTH` command with `requirepass` config |
| **TLS** | Optional TLS 1.2+ encryption |
| **Concurrency** | Fine-grained RW mutex, connection tracking, graceful shutdown |
| **DoS Protection** | Max clients, read/idle timeouts, max command size |
| **Observability** | Structured logging (slog), Prometheus metrics |
| **Extensibility** | Command registry pattern — add commands without touching the server loop |
| **Zero CGO** | Static binary, easy to containerize |

## Quick Start

```bash
# Build
make build

# Run (defaults to :6389)
./redigo

# Connect with redis-cli
redis-cli -p 6389 PING
# PONG

# With a password
REDIGO_REQUIRE_PASS=secret ./redigo
redis-cli -p 6389 -a secret PING
```

### Using Docker

```bash
# Build and run with docker-compose
make docker-up

# Or manually
docker build -t redigo .
docker run -p 6389:6389 redigo
```

## Configuration

RediGo is configured via environment variables, a JSON config file, or the
example `redigo.toml.example`. Environment variables take precedence.

### Environment variables

| Env var | Default | Description |
|---------|---------|-------------|
| `REDIGO_PORT` | `:6389` | TCP listen address |
| `REDIGO_BIND` | `` | Bind host (empty = all interfaces) |
| `REDIGO_MAX_CLIENTS` | `10000` | Max concurrent connections |
| `REDIGO_READ_TIMEOUT` | `0s` | Per-command read deadline (0 = none) |
| `REDIGO_IDLE_TIMEOUT` | `0s` | Idle connection timeout (0 = none) |
| `REDIGO_REQUIRE_PASS` | `` | Authentication password (empty = no auth) |
| `REDIGO_TLS` | `false` | Enable TLS |
| `REDIGO_TLS_CERT_FILE` | `` | TLS certificate file |
| `REDIGO_TLS_KEY_FILE` | `` | TLS private key file |
| `REDIGO_METRICS` | `false` | Enable Prometheus metrics |
| `REDIGO_METRICS_PORT` | `:9091` | Metrics HTTP listen address |
| `REDIGO_LOG_LEVEL` | `info` | `debug`\|`info`\|`warn`\|`error` |
| `REDIGO_MAX_COMMAND_LEN` | `536870912` | Max RESP bulk/array size (bytes) |
| `REDIGO_CONFIG` | `` | Path to JSON config file |
| `REDIGO_DIR` | `.` | Data directory |
| `REDIGO_APPEND_ONLY` | `false` | Enable AOF persistence (planned) |
| `REDIGO_APPEND_FSYNC` | `everysec` | AOF fsync policy |
| `REDIGO_REPLICA_OF` | `` | Replicate from `host:port` (planned) |

### Config file

Create a JSON config file (see `redigo.toml.example` for a documented
example):

```json
{
  "port": ":6389",
  "requirepass": "secret",
  "maxclients": 10000,
  "log_level": "info",
  "metrics": true,
  "metrics_port": ":9091"
}
```

Then run:
```bash
REDIGO_CONFIG=./config.json ./redigo
```

## Supported Commands

| Command | Example | Description |
|---------|---------|-------------|
| PING | `PING [msg]` | Server liveness check |
| ECHO | `ECHO msg` | Echo a message |
| AUTH | `AUTH password` | Authenticate with the server |
| SET | `SET key value [EX seconds]` | Store string value with optional TTL |
| GET | `GET key` | Retrieve string value |
| DEL | `DEL key [key ...]` | Delete one or more keys |
| UNLINK | `UNLINK key [key ...]` | Alias for DEL |
| EXISTS | `EXISTS key [key ...]` | Count existing keys |
| EXPIRE | `EXPIRE key seconds` | Set key TTL in seconds |
| TTL | `TTL key` | Get remaining TTL in seconds |
| PERSIST | `PERSIST key` | Remove key TTL |
| INCR | `INCR key` | Increment integer by 1 |
| DECR | `DECR key` | Decrement integer by 1 |
| INCRBY | `INCRBY key n` | Increment integer by n |
| DECRBY | `DECRBY key n` | Decrement integer by n |
| APPEND | `APPEND key value` | Append to string value |
| STRLEN | `STRLEN key` | String byte length |
| TYPE | `TYPE key` | Get value type |
| KEYS | `KEYS pattern` | List keys matching glob pattern |
| FLUSHDB | `FLUSHDB` | Remove all keys |
| FLUSHALL | `FLUSHALL` | Alias for FLUSHDB |
| DBSIZE | `DBSIZE` | Count keys in store |
| RANDOMKEY | `RANDOMKEY` | Return a random key |
| HSET | `HSET key f v [f v ...]` | Set hash fields |
| HGET | `HGET key field` | Get hash field value |
| HGETALL | `HGETALL key` | Get all hash fields+values |
| HDEL | `HDEL key field [field ...]` | Delete hash fields |
| HEXISTS | `HEXISTS key field` | Check hash field existence |
| JSON.SET | `JSON.SET key path value` | Set JSON at path |
| JSON.GET | `JSON.GET key path` | Get JSON at path |
| JSON.DEL | `JSON.DEL key path` | Delete JSON at path |
| JSON.TYPE | `JSON.TYPE key path` | Get JSON type at path |
| INFO | `INFO [section]` | Server information |

Full command documentation: [`docs/commands.md`](docs/commands.md)

## Architecture

```
cmd/redigo-server/   # Entry point: config, logging, metrics, TLS, graceful shutdown
internal/
  server/            # TCP server, connection tracking, auth, RESP loop
  command/           # Command registry + built-in commands
  protocol/          # RESP parsing and response formatting
  storage/           # In-memory engine, TTL heap, data types, benchmarks
  json/              # JSONPath parsing and manipulation
  logging/           # Structured logging (slog)
  metrics/           # Prometheus metrics
  persistence/       # RDB/AOF stubs (planned)
  pubsub/            # Pub/Sub stubs (planned)
  replication/       # Replication stubs (planned)
config/              # Configuration loading (env + JSON file)
```

### Design decisions

- **Command registry**: Commands implement the `Command` interface and are
  registered at startup. The server loop never changes when adding commands.
- **Streaming RESP parser**: Each connection gets a `bufio.Reader`, so commands
  split across TCP reads are reassembled correctly. Bulk string lengths are
  capped at 512 MB to prevent OOM.
- **Connection tracking**: The server tracks all active connections in a
  `sync.WaitGroup` so `SIGINT`/`SIGTERM` triggers graceful shutdown.
- **Authentication**: When `requirepass` is set, clients must `AUTH` before
  running commands (except `PING`, `INFO`, `QUIT`).
- **TTL heap**: A min-heap of expiry times drives a background eviction
  goroutine (1s interval). Stale heap entries are guarded against key
  overwrites.
- **No external runtime deps**: Only Prometheus client libraries for metrics;
  static binary with `CGO_ENABLED=0`.

## Building

```bash
make build          # build redigo binary
make run            # build and run
make test           # run all tests
make test-race      # run tests with race detector
make bench          # run storage benchmarks
make lint           # run golangci-lint
make fmt            # format Go source
make vet            # run go vet
make tidy           # tidy Go modules
make clean          # remove build artifacts
make release        # cross-platform builds (linux, darwin, windows)
make ci             # run fmt, vet, lint, test-race
make docker         # build Docker image
make docker-up      # start with docker-compose
```

## Observability

### Prometheus metrics

Enable with `REDIGO_METRICS=true`. Metrics are served on `REDIGO_METRICS_PORT`
(default `:9091`) at `/metrics`.

Key metrics:
- `redigo_connections` — active client connections
- `redigo_commands_total` — commands executed by name and result
- `redigo_command_duration_seconds` — command latency histogram
- `redigo_keyspace_keys` — number of keys in store
- `redigo_keys_expired_total` — keys expired by TTL
- `redigo_keys_evicted_total` — keys evicted by TTL checker

### Logging

Structured logging via `log/slog`. Control level with `REDIGO_LOG_LEVEL`.
Use JSON format in production by piping to a log collector.

## Testing

```bash
go test -race -count=1 ./...    # all tests with race detector
go test -bench=. -benchmem ./internal/storage/  # benchmarks
```

CI runs on every push/PR via GitHub Actions (`.github/workflows/ci.yml`).

## Contributing

1. Fork the repo
2. Create a feature branch
3. Add tests for new functionality
4. Ensure `make ci` passes
5. Open a pull request

## License

MIT
