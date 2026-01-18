package gateway

import (
	"testing"

	"github.com/sekoudoumbouya/mcp-gateway/internal/config"
)

func TestNewRouter(t *testing.T) {
	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"test": {
				URL:         "http://localhost:3001/mcp",
				Description: "Test server",
			},
			"search": {
				URL:          "https://search.example.com/mcp",
				Description:  "Search server",
				AllowedTools: []string{"search", "browse"},
			},
		},
	}

	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	if len(router.namespaces) != 2 {
		t.Errorf("len(namespaces) = %d, want %d", len(router.namespaces), 2)
	}

	// Check test namespace
	ns, ok := router.namespaces["test"]
	if !ok {
		t.Fatal("namespaces[test] not found")
	}
	if ns.Name != "test" {
		t.Errorf("ns.Name = %q, want %q", ns.Name, "test")
	}
	if ns.URL.String() != "http://localhost:3001/mcp" {
		t.Errorf("ns.URL = %q, want %q", ns.URL.String(), "http://localhost:3001/mcp")
	}

	// Check search namespace with allowed tools
	searchNs, ok := router.namespaces["search"]
	if !ok {
		t.Fatal("namespaces[search] not found")
	}
	if len(searchNs.AllowedTools) != 2 {
		t.Errorf("len(AllowedTools) = %d, want %d", len(searchNs.AllowedTools), 2)
	}
}

func TestNewRouter_InvalidURL(t *testing.T) {
	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"bad": {
				URL: "://invalid-url",
			},
		},
	}

	_, err := NewRouter(cfg)
	if err == nil {
		t.Fatal("NewRouter() expected error for invalid URL, got nil")
	}
}

func TestRouter_Resolve(t *testing.T) {
	router := setupTestRouter(t)

	tests := []struct {
		name      string
		namespace string
		wantURL   string
		wantErr   bool
	}{
		{
			name:      "existing namespace",
			namespace: "test",
			wantURL:   "http://localhost:3001/mcp",
			wantErr:   false,
		},
		{
			name:      "another namespace",
			namespace: "search",
			wantURL:   "https://search.example.com/mcp",
			wantErr:   false,
		},
		{
			name:      "nonexistent namespace",
			namespace: "unknown",
			wantURL:   "",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ns, err := router.Resolve(tt.namespace)
			if (err != nil) != tt.wantErr {
				t.Errorf("Resolve() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && ns.URL.String() != tt.wantURL {
				t.Errorf("Resolve().URL = %q, want %q", ns.URL.String(), tt.wantURL)
			}
		})
	}
}

func TestRouter_List(t *testing.T) {
	router := setupTestRouter(t)

	namespaces := router.List()
	if len(namespaces) != 2 {
		t.Errorf("len(List()) = %d, want %d", len(namespaces), 2)
	}

	// Check that both namespaces are present
	names := make(map[string]bool)
	for _, ns := range namespaces {
		names[ns.Name] = true
	}

	if !names["test"] {
		t.Error("List() missing 'test' namespace")
	}
	if !names["search"] {
		t.Error("List() missing 'search' namespace")
	}
}

func TestRouter_BuildTargetURL(t *testing.T) {
	router := setupTestRouter(t)

	tests := []struct {
		name      string
		namespace string
		path      string
		wantURL   string
		wantErr   bool
	}{
		{
			name:      "simple path",
			namespace: "test",
			path:      "/tools/list",
			wantURL:   "http://localhost:3001/mcp/tools/list",
			wantErr:   false,
		},
		{
			name:      "path without leading slash",
			namespace: "test",
			path:      "tools/call",
			wantURL:   "http://localhost:3001/mcp/tools/call",
			wantErr:   false,
		},
		{
			name:      "empty path",
			namespace: "test",
			path:      "",
			wantURL:   "http://localhost:3001/mcp/",
			wantErr:   false,
		},
		{
			name:      "unknown namespace",
			namespace: "unknown",
			path:      "/test",
			wantURL:   "",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url, err := router.BuildTargetURL(tt.namespace, tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("BuildTargetURL() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && url != tt.wantURL {
				t.Errorf("BuildTargetURL() = %q, want %q", url, tt.wantURL)
			}
		})
	}
}

func TestRouter_IsToolAllowed(t *testing.T) {
	router := setupTestRouter(t)

	tests := []struct {
		name      string
		namespace string
		tool      string
		want      bool
	}{
		{
			name:      "allowed tool",
			namespace: "search",
			tool:      "search",
			want:      true,
		},
		{
			name:      "another allowed tool",
			namespace: "search",
			tool:      "browse",
			want:      true,
		},
		{
			name:      "disallowed tool",
			namespace: "search",
			tool:      "delete",
			want:      false,
		},
		{
			name:      "namespace without restrictions",
			namespace: "test",
			tool:      "any_tool",
			want:      true,
		},
		{
			name:      "unknown namespace",
			namespace: "unknown",
			tool:      "any_tool",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := router.IsToolAllowed(tt.namespace, tt.tool)
			if got != tt.want {
				t.Errorf("IsToolAllowed() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRouter_IsToolAllowed_Wildcard(t *testing.T) {
	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"wildcard": {
				URL:          "http://localhost:3000/mcp",
				AllowedTools: []string{"*"},
			},
		},
	}

	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	// Wildcard should allow any tool
	if !router.IsToolAllowed("wildcard", "any_tool") {
		t.Error("IsToolAllowed() with wildcard = false, want true")
	}
	if !router.IsToolAllowed("wildcard", "another_tool") {
		t.Error("IsToolAllowed() with wildcard = false, want true")
	}
}

func TestRouter_Concurrency(t *testing.T) {
	router := setupTestRouter(t)

	// Test that concurrent reads don't cause issues
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				router.Resolve("test")
				router.List()
				router.IsToolAllowed("search", "search")
				router.BuildTargetURL("test", "/test")
			}
			done <- true
		}()
	}

	// Wait for all goroutines to complete
	for i := 0; i < 10; i++ {
		<-done
	}
}

// Helper function to create a test router
func setupTestRouter(t *testing.T) *Router {
	t.Helper()

	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"test": {
				URL:         "http://localhost:3001/mcp",
				Description: "Test server",
			},
			"search": {
				URL:          "https://search.example.com/mcp",
				Description:  "Search server",
				AllowedTools: []string{"search", "browse"},
			},
		},
	}

	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatalf("setupTestRouter() error = %v", err)
	}

	return router
}
