package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_ValidConfig(t *testing.T) {
	cfg, err := Load(filepath.Join("..", "..", "testdata", "config_valid.yaml"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Check server config
	if cfg.Server.Host != "127.0.0.1" {
		t.Errorf("Server.Host = %q, want %q", cfg.Server.Host, "127.0.0.1")
	}
	if cfg.Server.Port != 9090 {
		t.Errorf("Server.Port = %d, want %d", cfg.Server.Port, 9090)
	}

	// Check database config
	if cfg.Database.Path != ":memory:" {
		t.Errorf("Database.Path = %q, want %q", cfg.Database.Path, ":memory:")
	}

	// Check namespaces
	if len(cfg.Namespaces) != 2 {
		t.Errorf("len(Namespaces) = %d, want %d", len(cfg.Namespaces), 2)
	}

	testServer, ok := cfg.Namespaces["test-server"]
	if !ok {
		t.Fatal("Namespaces[test-server] not found")
	}
	if testServer.URL != "http://localhost:3001/mcp" {
		t.Errorf("Namespaces[test-server].URL = %q, want %q", testServer.URL, "http://localhost:3001/mcp")
	}

	restrictedServer, ok := cfg.Namespaces["restricted-server"]
	if !ok {
		t.Fatal("Namespaces[restricted-server] not found")
	}
	if len(restrictedServer.AllowedTools) != 2 {
		t.Errorf("len(AllowedTools) = %d, want %d", len(restrictedServer.AllowedTools), 2)
	}

	// Check auth config
	if !cfg.Auth.Enabled {
		t.Error("Auth.Enabled = false, want true")
	}
	if len(cfg.Auth.APIKeys) != 3 {
		t.Errorf("len(Auth.APIKeys) = %d, want %d", len(cfg.Auth.APIKeys), 3)
	}

	// Check specific API key
	limitedKey, ok := cfg.Auth.APIKeys["limited-key-789"]
	if !ok {
		t.Fatal("APIKeys[limited-key-789] not found")
	}
	if limitedKey.UserID != "limited-user" {
		t.Errorf("APIKeys[limited-key-789].UserID = %q, want %q", limitedKey.UserID, "limited-user")
	}
	if len(limitedKey.Namespaces) != 1 || limitedKey.Namespaces[0] != "test-server" {
		t.Errorf("APIKeys[limited-key-789].Namespaces = %v, want [test-server]", limitedKey.Namespaces)
	}

	// Check rate limit config
	if !cfg.RateLimit.Enabled {
		t.Error("RateLimit.Enabled = false, want true")
	}
	if cfg.RateLimit.RequestsPerMin != 60 {
		t.Errorf("RateLimit.RequestsPerMin = %d, want %d", cfg.RateLimit.RequestsPerMin, 60)
	}
}

func TestLoad_MinimalConfig(t *testing.T) {
	cfg, err := Load(filepath.Join("..", "..", "testdata", "config_minimal.yaml"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Check defaults are applied
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("Server.Host = %q, want default %q", cfg.Server.Host, "0.0.0.0")
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("Server.Port = %d, want default %d", cfg.Server.Port, 8080)
	}
	if cfg.Database.Path != "gateway.duckdb" {
		t.Errorf("Database.Path = %q, want default %q", cfg.Database.Path, "gateway.duckdb")
	}
	if cfg.RateLimit.RequestsPerMin != 100 {
		t.Errorf("RateLimit.RequestsPerMin = %d, want default %d", cfg.RateLimit.RequestsPerMin, 100)
	}
	if cfg.RateLimit.BurstSize != 10 {
		t.Errorf("RateLimit.BurstSize = %d, want default %d", cfg.RateLimit.BurstSize, 10)
	}
}

func TestLoad_InvalidConfigs(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		wantErr string
	}{
		{
			name:    "no namespaces",
			file:    "config_invalid_no_namespaces.yaml",
			wantErr: "at least one namespace must be configured",
		},
		{
			name:    "empty namespace URL",
			file:    "config_invalid_namespace_url.yaml",
			wantErr: `namespace "bad-server" has no URL configured`,
		},
		{
			name:    "invalid URL scheme",
			file:    "config_invalid_url_scheme.yaml",
			wantErr: `namespace "bad-server" URL must be http:// or https://`,
		},
		{
			name:    "auth enabled no keys",
			file:    "config_invalid_auth.yaml",
			wantErr: "auth is enabled but no API keys configured",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(filepath.Join("..", "..", "testdata", tt.file))
			if err == nil {
				t.Fatal("Load() expected error, got nil")
			}
			if !contains(err.Error(), tt.wantErr) {
				t.Errorf("Load() error = %q, want containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestLoad_FileNotFound(t *testing.T) {
	_, err := Load("nonexistent.yaml")
	if err == nil {
		t.Fatal("Load() expected error for nonexistent file, got nil")
	}
}

func TestLoad_EnvironmentVariableExpansion(t *testing.T) {
	// Set test environment variables
	os.Setenv("TEST_HOST", "192.168.1.100")
	os.Setenv("TEST_DB_PATH", "/tmp/test.duckdb")
	os.Setenv("TEST_MCP_URL", "http://mcp-server:3000/mcp")
	defer func() {
		os.Unsetenv("TEST_HOST")
		os.Unsetenv("TEST_DB_PATH")
		os.Unsetenv("TEST_MCP_URL")
	}()

	cfg, err := Load(filepath.Join("..", "..", "testdata", "config_env_vars.yaml"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Server.Host != "192.168.1.100" {
		t.Errorf("Server.Host = %q, want %q", cfg.Server.Host, "192.168.1.100")
	}
	if cfg.Database.Path != "/tmp/test.duckdb" {
		t.Errorf("Database.Path = %q, want %q", cfg.Database.Path, "/tmp/test.duckdb")
	}

	ns, ok := cfg.Namespaces["env-server"]
	if !ok {
		t.Fatal("Namespaces[env-server] not found")
	}
	if ns.URL != "http://mcp-server:3000/mcp" {
		t.Errorf("Namespaces[env-server].URL = %q, want %q", ns.URL, "http://mcp-server:3000/mcp")
	}
}

func TestLoad_EnvironmentVariableOverrides(t *testing.T) {
	// Set override environment variables
	os.Setenv("GATEWAY_HOST", "override-host")
	os.Setenv("GATEWAY_PORT", "9999")
	os.Setenv("GATEWAY_DB_PATH", "/override/path.duckdb")
	defer func() {
		os.Unsetenv("GATEWAY_HOST")
		os.Unsetenv("GATEWAY_PORT")
		os.Unsetenv("GATEWAY_DB_PATH")
	}()

	cfg, err := Load(filepath.Join("..", "..", "testdata", "config_valid.yaml"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Environment variables should override config file values
	if cfg.Server.Host != "override-host" {
		t.Errorf("Server.Host = %q, want %q", cfg.Server.Host, "override-host")
	}
	if cfg.Server.Port != 9999 {
		t.Errorf("Server.Port = %d, want %d", cfg.Server.Port, 9999)
	}
	if cfg.Database.Path != "/override/path.duckdb" {
		t.Errorf("Database.Path = %q, want %q", cfg.Database.Path, "/override/path.duckdb")
	}
}

func TestConfig_Address(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{
			Host: "127.0.0.1",
			Port: 8080,
		},
	}

	addr := cfg.Address()
	if addr != "127.0.0.1:8080" {
		t.Errorf("Address() = %q, want %q", addr, "127.0.0.1:8080")
	}
}

func TestApplyDefaults(t *testing.T) {
	cfg := &Config{}
	cfg.applyDefaults()

	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("Server.Host = %q, want %q", cfg.Server.Host, "0.0.0.0")
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("Server.Port = %d, want %d", cfg.Server.Port, 8080)
	}
	if cfg.Database.Path != "gateway.duckdb" {
		t.Errorf("Database.Path = %q, want %q", cfg.Database.Path, "gateway.duckdb")
	}
	if cfg.RateLimit.RequestsPerMin != 100 {
		t.Errorf("RateLimit.RequestsPerMin = %d, want %d", cfg.RateLimit.RequestsPerMin, 100)
	}
	if cfg.RateLimit.BurstSize != 10 {
		t.Errorf("RateLimit.BurstSize = %d, want %d", cfg.RateLimit.BurstSize, 10)
	}
}

func TestApplyDefaults_DoesNotOverwrite(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{
			Host: "custom-host",
			Port: 3000,
		},
		Database: DatabaseConfig{
			Path: "custom.duckdb",
		},
		RateLimit: RateLimitConfig{
			RequestsPerMin: 50,
			BurstSize:      25,
		},
	}
	cfg.applyDefaults()

	// Custom values should be preserved
	if cfg.Server.Host != "custom-host" {
		t.Errorf("Server.Host = %q, want %q", cfg.Server.Host, "custom-host")
	}
	if cfg.Server.Port != 3000 {
		t.Errorf("Server.Port = %d, want %d", cfg.Server.Port, 3000)
	}
	if cfg.Database.Path != "custom.duckdb" {
		t.Errorf("Database.Path = %q, want %q", cfg.Database.Path, "custom.duckdb")
	}
	if cfg.RateLimit.RequestsPerMin != 50 {
		t.Errorf("RateLimit.RequestsPerMin = %d, want %d", cfg.RateLimit.RequestsPerMin, 50)
	}
	if cfg.RateLimit.BurstSize != 25 {
		t.Errorf("RateLimit.BurstSize = %d, want %d", cfg.RateLimit.BurstSize, 25)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *Config
		wantErr bool
	}{
		{
			name: "valid config",
			cfg: &Config{
				Namespaces: map[string]NamespaceConfig{
					"test": {URL: "http://localhost:3000/mcp"},
				},
			},
			wantErr: false,
		},
		{
			name: "valid config with https",
			cfg: &Config{
				Namespaces: map[string]NamespaceConfig{
					"test": {URL: "https://secure.example.com/mcp"},
				},
			},
			wantErr: false,
		},
		{
			name:    "no namespaces",
			cfg:     &Config{},
			wantErr: true,
		},
		{
			name: "empty namespace URL",
			cfg: &Config{
				Namespaces: map[string]NamespaceConfig{
					"test": {URL: ""},
				},
			},
			wantErr: true,
		},
		{
			name: "invalid URL scheme",
			cfg: &Config{
				Namespaces: map[string]NamespaceConfig{
					"test": {URL: "ftp://localhost/mcp"},
				},
			},
			wantErr: true,
		},
		{
			name: "auth enabled no keys",
			cfg: &Config{
				Namespaces: map[string]NamespaceConfig{
					"test": {URL: "http://localhost:3000/mcp"},
				},
				Auth: AuthConfig{
					Enabled: true,
					APIKeys: map[string]APIKey{},
				},
			},
			wantErr: true,
		},
		{
			name: "auth enabled with keys",
			cfg: &Config{
				Namespaces: map[string]NamespaceConfig{
					"test": {URL: "http://localhost:3000/mcp"},
				},
				Auth: AuthConfig{
					Enabled: true,
					APIKeys: map[string]APIKey{
						"key1": {UserID: "user1"},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "auth disabled no keys",
			cfg: &Config{
				Namespaces: map[string]NamespaceConfig{
					"test": {URL: "http://localhost:3000/mcp"},
				},
				Auth: AuthConfig{
					Enabled: false,
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// Helper function to check if a string contains a substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
