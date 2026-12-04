package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Port != ":6389" {
		t.Fatalf("expected default port :6389, got %q", cfg.Port)
	}
	if cfg.MaxClients != 10000 {
		t.Fatalf("expected default maxclients 10000, got %d", cfg.MaxClients)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("expected default log_level info, got %q", cfg.LogLevel)
	}
	if cfg.MaxCommandLen != 512*1024*1024 {
		t.Fatalf("expected default max_command_len 512MB, got %d", cfg.MaxCommandLen)
	}
}

func TestLoadConfigEmptyPath(t *testing.T) {
	cfg, err := LoadConfig("")
	if err != nil {
		t.Fatalf("expected no error for empty path, got %v", err)
	}
	if cfg.Port != ":6389" {
		t.Fatalf("expected default port, got %q", cfg.Port)
	}
}

func TestValidateMaxClients(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxClients = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error for maxclients=0")
	}
	cfg.MaxClients = -1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error for maxclients=-1")
	}
	cfg.MaxClients = 1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected no error for maxclients=1, got %v", err)
	}
}

func TestValidateAppendFSync(t *testing.T) {
	cfg := DefaultConfig()
	for _, v := range []string{"always", "everysec", "no"} {
		cfg.AppendFSync = v
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected no error for appendfsync=%q, got %v", v, err)
		}
	}
	cfg.AppendFSync = "invalid"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error for invalid appendfsync")
	}
}

func TestValidateTLS(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TLS = true
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error for TLS without cert/key")
	}
	cfg.TLSCertFile = "cert.pem"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error for TLS without key")
	}
	cfg.TLSKeyFile = "key.pem"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected no error for TLS with cert+key, got %v", err)
	}
}

func TestValidateLogLevel(t *testing.T) {
	cfg := DefaultConfig()
	for _, v := range []string{"debug", "info", "warn", "warning", "error"} {
		cfg.LogLevel = v
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected no error for log_level=%q, got %v", v, err)
		}
	}
	cfg.LogLevel = "invalid"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error for invalid log_level")
	}
}

func TestLoadConfigFromEnv(t *testing.T) {
	// Save and set env vars
	oldPort := os.Getenv("REDIGO_PORT")
	os.Setenv("REDIGO_PORT", ":12345")
	os.Setenv("REDIGO_REQUIRE_PASS", "testpass")
	os.Setenv("REDIGO_MAX_CLIENTS", "50")
	os.Setenv("REDIGO_LOG_LEVEL", "debug")
	defer func() {
		if oldPort == "" {
			os.Unsetenv("REDIGO_PORT")
		} else {
			os.Setenv("REDIGO_PORT", oldPort)
		}
		os.Unsetenv("REDIGO_REQUIRE_PASS")
		os.Unsetenv("REDIGO_MAX_CLIENTS")
		os.Unsetenv("REDIGO_LOG_LEVEL")
	}()

	cfg, err := LoadConfig("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != ":12345" {
		t.Fatalf("expected port :12345 from env, got %q", cfg.Port)
	}
	if cfg.RequirePass != "testpass" {
		t.Fatalf("expected requirepass testpass from env, got %q", cfg.RequirePass)
	}
	if cfg.MaxClients != 50 {
		t.Fatalf("expected maxclients 50 from env, got %d", cfg.MaxClients)
	}
	if cfg.LogLevel != "debug" {
		t.Fatalf("expected log_level debug from env, got %q", cfg.LogLevel)
	}
}

func TestLoadConfigFromFile(t *testing.T) {
	// Create a temp JSON config file
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
		"port": ":9999",
		"requirepass": "filepass",
		"maxclients": 77,
		"log_level": "warn"
	}`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != ":9999" {
		t.Fatalf("expected port :9999 from file, got %q", cfg.Port)
	}
	if cfg.RequirePass != "filepass" {
		t.Fatalf("expected requirepass filepass from file, got %q", cfg.RequirePass)
	}
	if cfg.MaxClients != 77 {
		t.Fatalf("expected maxclients 77 from file, got %d", cfg.MaxClients)
	}
	if cfg.LogLevel != "warn" {
		t.Fatalf("expected log_level warn from file, got %q", cfg.LogLevel)
	}
}

func TestConfigAddress(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Address() != ":6389" {
		t.Fatalf("expected address :6389, got %q", cfg.Address())
	}

	cfg.Bind = "127.0.0.1"
	if cfg.Address() != "127.0.0.1:6389" {
		t.Fatalf("expected address 127.0.0.1:6389, got %q", cfg.Address())
	}
}
