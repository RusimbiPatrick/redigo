package config

// Config holds the runtime configuration for the redigo server.
type Config struct {
	Port        string `toml:"port"`
	Dir         string `toml:"dir"`
	AppendOnly  bool   `toml:"appendonly"`
	ReplicaOf   string `toml:"replicaof"`
	RequirePass string `toml:"requirepass"`
}

// LoadConfig reads configuration from path. File-based parsing is not yet
// wired, so LoadConfig returns a sensible default configuration.
func LoadConfig(path string) (*Config, error) {
	_ = path
	return &Config{
		Port: ":6389",
	}, nil
}
