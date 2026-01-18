package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config represents the gateway configuration
type Config struct {
	Server     ServerConfig              `yaml:"server"`
	Database   DatabaseConfig            `yaml:"database"`
	Namespaces map[string]NamespaceConfig `yaml:"namespaces"`
	Auth       AuthConfig                `yaml:"auth"`
	RateLimit  RateLimitConfig           `yaml:"rate_limit"`
}

// ServerConfig defines HTTP server settings
type ServerConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

// DatabaseConfig defines DuckDB settings
type DatabaseConfig struct {
	Path string `yaml:"path"`
}

// NamespaceConfig defines an MCP server endpoint mapping
type NamespaceConfig struct {
	URL         string   `yaml:"url"`
	Description string   `yaml:"description"`
	AllowedTools []string `yaml:"allowed_tools,omitempty"`
}

// AuthConfig defines authentication settings
type AuthConfig struct {
	Enabled bool              `yaml:"enabled"`
	APIKeys map[string]APIKey `yaml:"api_keys"`
}

// APIKey defines an API key with associated user info
type APIKey struct {
	UserID      string   `yaml:"user_id"`
	Description string   `yaml:"description"`
	Namespaces  []string `yaml:"namespaces,omitempty"` // empty = all namespaces
}

// RateLimitConfig defines rate limiting settings
type RateLimitConfig struct {
	Enabled         bool `yaml:"enabled"`
	RequestsPerMin  int  `yaml:"requests_per_minute"`
	BurstSize       int  `yaml:"burst_size"`
}

// Load reads configuration from a YAML file and environment variables
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	// Expand environment variables in the config
	expanded := os.ExpandEnv(string(data))

	var cfg Config
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	// Apply defaults
	cfg.applyDefaults()

	// Apply environment variable overrides
	cfg.applyEnvOverrides()

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("validating config: %w", err)
	}

	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Server.Host == "" {
		c.Server.Host = "0.0.0.0"
	}
	if c.Server.Port == 0 {
		c.Server.Port = 8080
	}
	if c.Database.Path == "" {
		c.Database.Path = "gateway.duckdb"
	}
	if c.RateLimit.RequestsPerMin == 0 {
		c.RateLimit.RequestsPerMin = 100
	}
	if c.RateLimit.BurstSize == 0 {
		c.RateLimit.BurstSize = 10
	}
}

func (c *Config) applyEnvOverrides() {
	if host := os.Getenv("GATEWAY_HOST"); host != "" {
		c.Server.Host = host
	}
	if port := os.Getenv("GATEWAY_PORT"); port != "" {
		var p int
		fmt.Sscanf(port, "%d", &p)
		if p > 0 {
			c.Server.Port = p
		}
	}
	if dbPath := os.Getenv("GATEWAY_DB_PATH"); dbPath != "" {
		c.Database.Path = dbPath
	}
}

func (c *Config) validate() error {
	if len(c.Namespaces) == 0 {
		return fmt.Errorf("at least one namespace must be configured")
	}

	for name, ns := range c.Namespaces {
		if ns.URL == "" {
			return fmt.Errorf("namespace %q has no URL configured", name)
		}
		if !strings.HasPrefix(ns.URL, "http://") && !strings.HasPrefix(ns.URL, "https://") {
			return fmt.Errorf("namespace %q URL must be http:// or https://", name)
		}
	}

	if c.Auth.Enabled && len(c.Auth.APIKeys) == 0 {
		return fmt.Errorf("auth is enabled but no API keys configured")
	}

	return nil
}

// Address returns the server listen address
func (c *Config) Address() string {
	return fmt.Sprintf("%s:%d", c.Server.Host, c.Server.Port)
}
