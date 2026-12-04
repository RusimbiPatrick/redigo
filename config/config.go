package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds the runtime configuration for the redigo server.
// Values can be set via config file (TOML/YAML/JSON), environment variables,
// or command-line flags. Environment variables take precedence over file
// values, and command-line flags take precedence over environment variables.
type Config struct {
	// Network
	Port        string        `toml:"port" json:"port" env:"REDIGO_PORT"`
	Bind        string        `toml:"bind" json:"bind" env:"REDIGO_BIND"`
	MaxClients  int           `toml:"maxclients" json:"maxclients" env:"REDIGO_MAX_CLIENTS"`
	ReadTimeout time.Duration `toml:"read_timeout" json:"read_timeout" env:"REDIGO_READ_TIMEOUT"`

	// Persistence
	Dir         string `toml:"dir" json:"dir" env:"REDIGO_DIR"`
	AppendOnly  bool   `toml:"appendonly" json:"appendonly" env:"REDIGO_APPEND_ONLY"`
	AppendFSync string `toml:"appendfsync" json:"appendfsync" env:"REDIGO_APPEND_FSYNC"` // everysec|always|no

	// Replication
	ReplicaOf string `toml:"replicaof" json:"replicaof" env:"REDIGO_REPLICA_OF"`

	// Security
	RequirePass string `toml:"requirepass" json:"requirepass" env:"REDIGO_REQUIRE_PASS"`
	TLS         bool   `toml:"tls" json:"tls" env:"REDIGO_TLS"`
	TLSCertFile string `toml:"tls_cert_file" json:"tls_cert_file" env:"REDIGO_TLS_CERT_FILE"`
	TLSKeyFile  string `toml:"tls_key_file" json:"tls_key_file" env:"REDIGO_TLS_KEY_FILE"`

	// Observability
	Metrics     bool   `toml:"metrics" json:"metrics" env:"REDIGO_METRICS"`
	MetricsPort string `toml:"metrics_port" json:"metrics_port" env:"REDIGO_METRICS_PORT"`
	LogLevel    string `toml:"log_level" json:"log_level" env:"REDIGO_LOG_LEVEL"` // debug|info|warn|error

	// Limits
	MaxCommandLen int           `toml:"max_command_len" json:"max_command_len" env:"REDIGO_MAX_COMMAND_LEN"`
	IdleTimeout   time.Duration `toml:"idle_timeout" json:"idle_timeout" env:"REDIGO_IDLE_TIMEOUT"`
}

// DefaultConfig returns a production-sensible default configuration.
func DefaultConfig() *Config {
	return &Config{
		Port:          ":6389",
		Bind:          "",
		MaxClients:    10000,
		ReadTimeout:   0, // no per-command deadline by default
		Dir:           ".",
		AppendOnly:    false,
		AppendFSync:   "everysec",
		ReplicaOf:     "",
		RequirePass:   "",
		TLS:           false,
		TLSCertFile:   "",
		TLSKeyFile:    "",
		Metrics:       false,
		MetricsPort:   ":9091",
		LogLevel:      "info",
		MaxCommandLen: 512 * 1024 * 1024, // 512 MB (Redis proto-max-bulk-len default)
		IdleTimeout:   0,                 // no idle timeout by default
	}
}

// LoadConfig reads configuration from path. If path is empty, defaults are
// returned. Environment variables (REDIGO_*) override file values. Unknown
// keys in the config file are ignored for forward compatibility.
func LoadConfig(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path != "" {
		if err := loadFromFile(cfg, path); err != nil {
			return nil, fmt.Errorf("loading config from %s: %w", path, err)
		}
	}

	if err := loadFromEnv(cfg); err != nil {
		return nil, fmt.Errorf("loading config from environment: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, nil
}

// Validate checks that the configuration is internally consistent.
func (c *Config) Validate() error {
	if c.MaxClients < 1 {
		return errors.New("maxclients must be >= 1")
	}
	if c.AppendFSync != "" && c.AppendFSync != "always" && c.AppendFSync != "everysec" && c.AppendFSync != "no" {
		return fmt.Errorf("appendfsync must be one of: always, everysec, no (got %q)", c.AppendFSync)
	}
	if c.TLS {
		if c.TLSCertFile == "" || c.TLSKeyFile == "" {
			return errors.New("tls_cert_file and tls_key_file are required when tls is enabled")
		}
	}
	if c.LogLevel != "" {
		switch strings.ToLower(c.LogLevel) {
		case "debug", "info", "warn", "warning", "error":
		default:
			return fmt.Errorf("log_level must be one of: debug, info, warn, error (got %q)", c.LogLevel)
		}
	}
	return nil
}

// Address returns the full listen address (bind:port or :port).
func (c *Config) Address() string {
	if c.Bind != "" {
		return netJoinHostPort(c.Bind, c.Port)
	}
	return c.Port
}

// netJoinHostPort joins host and port like net.JoinHostPort but avoids an
// import cycle when bind is empty. Port may include a leading colon.
func netJoinHostPort(host, port string) string {
	if host == "" {
		return port
	}
	port = strings.TrimPrefix(port, ":")
	return host + ":" + port
}

// loadFromEnv reads REDIGO_* environment variables into cfg.
func loadFromEnv(cfg *Config) error {
	fields := []struct {
		dst *string
		key string
	}{
		{&cfg.Port, "REDIGO_PORT"},
		{&cfg.Bind, "REDIGO_BIND"},
		{&cfg.RequirePass, "REDIGO_REQUIRE_PASS"},
		{&cfg.TLSCertFile, "REDIGO_TLS_CERT_FILE"},
		{&cfg.TLSKeyFile, "REDIGO_TLS_KEY_FILE"},
		{&cfg.MetricsPort, "REDIGO_METRICS_PORT"},
		{&cfg.LogLevel, "REDIGO_LOG_LEVEL"},
		{&cfg.Dir, "REDIGO_DIR"},
		{&cfg.AppendFSync, "REDIGO_APPEND_FSYNC"},
		{&cfg.ReplicaOf, "REDIGO_REPLICA_OF"},
	}
	for _, f := range fields {
		if v := os.Getenv(f.key); v != "" {
			*f.dst = v
		}
	}

	boolFields := []struct {
		dst *bool
		key string
	}{
		{&cfg.AppendOnly, "REDIGO_APPEND_ONLY"},
		{&cfg.TLS, "REDIGO_TLS"},
		{&cfg.Metrics, "REDIGO_METRICS"},
	}
	for _, f := range boolFields {
		if v := os.Getenv(f.key); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("%s: invalid boolean %q: %w", f.key, v, err)
			}
			*f.dst = b
		}
	}

	intFields := []struct {
		dst *int
		key string
	}{
		{&cfg.MaxClients, "REDIGO_MAX_CLIENTS"},
		{&cfg.MaxCommandLen, "REDIGO_MAX_COMMAND_LEN"},
	}
	for _, f := range intFields {
		if v := os.Getenv(f.key); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("%s: invalid integer %q: %w", f.key, v, err)
			}
			*f.dst = n
		}
	}

	durationFields := []struct {
		dst *time.Duration
		key string
	}{
		{&cfg.ReadTimeout, "REDIGO_READ_TIMEOUT"},
		{&cfg.IdleTimeout, "REDIGO_IDLE_TIMEOUT"},
	}
	for _, f := range durationFields {
		if v := os.Getenv(f.key); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil {
				return fmt.Errorf("%s: invalid duration %q: %w", f.key, v, err)
			}
			*f.dst = d
		}
	}

	return nil
}

// loadFromFile reads a JSON configuration file into cfg.
// TOML and YAML are not yet supported; the toml tags on the struct are
// reserved for future use with a TOML library.
func loadFromFile(cfg *Config, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return fmt.Errorf("parsing config file: %w", err)
	}
	return nil
}
