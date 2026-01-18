//go:build integration

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sekoudoumbouya/mcp-gateway/internal/analytics"
	"github.com/sekoudoumbouya/mcp-gateway/internal/api"
	"github.com/sekoudoumbouya/mcp-gateway/internal/auth"
	"github.com/sekoudoumbouya/mcp-gateway/internal/config"
	"github.com/sekoudoumbouya/mcp-gateway/internal/db"
	"github.com/sekoudoumbouya/mcp-gateway/internal/gateway"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// setupIntegrationTest creates a full gateway setup for integration testing
func setupIntegrationTest(t *testing.T, mockMCPServer *httptest.Server) (*gin.Engine, *db.DB, func()) {
	t.Helper()

	// Create test config
	cfg := &config.Config{
		Server: config.ServerConfig{
			Host: "localhost",
			Port: 0, // Use any available port
		},
		Namespaces: map[string]config.NamespaceConfig{
			"test": {
				URL:         mockMCPServer.URL,
				Description: "Test MCP server",
			},
			"restricted": {
				URL:          mockMCPServer.URL,
				Description:  "Restricted MCP server",
				AllowedTools: []string{"allowed_tool"},
			},
		},
		Auth: config.AuthConfig{
			Enabled: true,
			APIKeys: map[string]config.APIKey{
				"test-key": {
					UserID:      "test-user",
					Description: "Test API key",
				},
				"restricted-key": {
					UserID:     "restricted-user",
					Namespaces: []string{"test"},
				},
			},
		},
	}

	// Create database
	testDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}

	// Create components
	router, err := gateway.NewRouter(cfg)
	if err != nil {
		testDB.Close()
		t.Fatalf("gateway.NewRouter() error = %v", err)
	}

	eventLogger := db.NewEventLogger(testDB)
	handler := gateway.NewHandler(router, eventLogger)
	authMiddleware := auth.NewMiddleware(cfg)
	analyticsService := analytics.NewService(testDB.DB)
	analyticsAPI := api.NewAnalyticsAPI(analyticsService)

	// Setup Gin router
	r := gin.New()

	// Health endpoint (no auth)
	r.GET("/health", handler.HealthCheck)

	// MCP endpoints
	mcpGroup := r.Group("/mcp")
	mcpGroup.Use(authMiddleware.Authenticate())
	mcpGroup.POST("/:namespace", handler.HandleMCP)

	// Namespaces endpoint
	r.GET("/namespaces", handler.ListNamespaces)

	// Analytics endpoints
	analyticsGroup := r.Group("/analytics")
	analyticsGroup.Use(authMiddleware.Authenticate())
	analyticsAPI.RegisterRoutes(analyticsGroup)

	cleanup := func() {
		testDB.Close()
	}

	return r, testDB, cleanup
}

// createMockMCPServer creates a mock MCP server for testing
func createMockMCPServer(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			JSONRPC string `json:"jsonrpc"`
			ID      any    `json:"id"`
			Method  string `json:"method"`
			Params  struct {
				Name string `json:"name"`
			} `json:"params"`
		}

		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &req)

		var resp any
		switch req.Method {
		case "tools/list":
			resp = map[string]interface{}{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]interface{}{
					"tools": []interface{}{
						map[string]interface{}{
							"name":        "allowed_tool",
							"description": "An allowed tool",
						},
						map[string]interface{}{
							"name":        "another_tool",
							"description": "Another tool",
						},
					},
				},
			}
		case "tools/call":
			resp = map[string]interface{}{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]interface{}{
					"content": []interface{}{
						map[string]interface{}{
							"type": "text",
							"text": "Tool executed successfully",
						},
					},
				},
			}
		default:
			resp = map[string]interface{}{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"error": map[string]interface{}{
					"code":    -32601,
					"message": "Method not found",
				},
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
}

func TestIntegration_HealthCheck(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, _, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)

	if resp["status"] != "healthy" {
		t.Errorf("status = %v, want 'healthy'", resp["status"])
	}
}

func TestIntegration_ListNamespaces(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, _, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/namespaces", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)

	namespaces, ok := resp["namespaces"].([]interface{})
	if !ok {
		t.Fatal("response missing namespaces array")
	}

	if len(namespaces) != 2 {
		t.Errorf("namespaces count = %d, want 2", len(namespaces))
	}
}

func TestIntegration_AuthRequired(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, _, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	// Request without auth header
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestIntegration_ValidAuth(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, _, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)

	if resp["jsonrpc"] != "2.0" {
		t.Errorf("jsonrpc = %v, want '2.0'", resp["jsonrpc"])
	}
	if resp["result"] == nil {
		t.Error("response missing result")
	}
}

func TestIntegration_NamespaceAccessDenied(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, _, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	// Use restricted-key which only has access to "test" namespace
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp/restricted", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer restricted-key")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestIntegration_ToolNotAllowed(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, _, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	// Try to call a disallowed tool on the restricted namespace
	reqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"forbidden_tool"}}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp/restricted", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusForbidden)
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)

	errObj, _ := resp["error"].(map[string]interface{})
	msg, _ := errObj["message"].(string)
	if !strings.Contains(msg, "Tool not allowed") {
		t.Errorf("error message = %q, want containing 'Tool not allowed'", msg)
	}
}

func TestIntegration_ToolAllowed(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, _, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	// Call an allowed tool on the restricted namespace
	reqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"allowed_tool"}}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp/restricted", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestIntegration_EventLogging(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, testDB, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	// Make a request
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	// Give the logging goroutine a moment
	time.Sleep(100 * time.Millisecond)

	// Check that event was logged
	var count int
	err := testDB.QueryRow("SELECT COUNT(*) FROM events WHERE user_id = 'test-user'").Scan(&count)
	if err != nil {
		t.Fatalf("Query events: %v", err)
	}

	if count != 1 {
		t.Errorf("events count = %d, want 1", count)
	}

	// Check event details
	var userID, namespace, method string
	err = testDB.QueryRow("SELECT user_id, namespace, method FROM events WHERE user_id = 'test-user'").Scan(&userID, &namespace, &method)
	if err != nil {
		t.Fatalf("Query event details: %v", err)
	}

	if userID != "test-user" {
		t.Errorf("user_id = %q, want %q", userID, "test-user")
	}
	if namespace != "test" {
		t.Errorf("namespace = %q, want %q", namespace, "test")
	}
	if method != "tools/list" {
		t.Errorf("method = %q, want %q", method, "tools/list")
	}
}

func TestIntegration_AnalyticsEndpoints(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, testDB, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	// Insert some test events directly
	_, err := testDB.Exec(`
		INSERT INTO events (user_id, namespace, method, tool_name, request_size, response_size, latency_ms, status_code, error_message, metadata)
		VALUES
			('test-user', 'test', 'tools/call', 'tool1', 100, 500, 50.0, 200, '', '{}'),
			('test-user', 'test', 'tools/call', 'tool1', 100, 500, 60.0, 200, '', '{}'),
			('other-user', 'test', 'tools/call', 'tool2', 100, 500, 100.0, 200, '', '{}')
	`)
	if err != nil {
		t.Fatalf("Insert test events: %v", err)
	}

	tests := []struct {
		name     string
		path     string
		wantCode int
	}{
		{"usage", "/analytics/usage?period=24h", http.StatusOK},
		{"usage by tool", "/analytics/usage?period=24h&group_by=tool", http.StatusOK},
		{"user usage", "/analytics/usage/test-user?period=24h", http.StatusOK},
		{"tool popularity", "/analytics/tools?period=24h&limit=10", http.StatusOK},
		{"timeseries", "/analytics/timeseries?period=24h&bucket=1h", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			req.Header.Set("Authorization", "Bearer test-key")
			r.ServeHTTP(w, req)

			if w.Code != tt.wantCode {
				t.Errorf("status code = %d, want %d", w.Code, tt.wantCode)
			}
		})
	}
}

func TestIntegration_SSEStreaming(t *testing.T) {
	// Create SSE mock server
	sseServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)

		// Write SSE events
		events := []string{
			"event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"partial\":true}}\n\n",
			"event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"complete\":true}}\n\n",
		}
		for _, e := range events {
			w.Write([]byte(e))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer sseServer.Close()

	r, _, cleanup := setupIntegrationTest(t, sseServer)
	defer cleanup()

	reqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"streaming_tool"}}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	contentType := w.Header().Get("Content-Type")
	if contentType != "text/event-stream" {
		t.Errorf("Content-Type = %q, want %q", contentType, "text/event-stream")
	}

	// Verify body contains SSE events
	body := w.Body.String()
	if !strings.Contains(body, "event:") || !strings.Contains(body, "data:") {
		t.Errorf("response body does not contain SSE events: %q", body)
	}
}

func TestIntegration_UnknownNamespace(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, _, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp/nonexistent", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestIntegration_InvalidJSON(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, _, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(`not valid json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestIntegration_FullRequestCycle(t *testing.T) {
	mockServer := createMockMCPServer(t)
	defer mockServer.Close()

	r, testDB, cleanup := setupIntegrationTest(t, mockServer)
	defer cleanup()

	// 1. Check health
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("health check failed: %d", w.Code)
	}

	// 2. List namespaces
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/namespaces", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list namespaces failed: %d", w.Code)
	}

	// 3. List tools
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/mcp/test", bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("tools/list failed: %d", w.Code)
	}

	// 4. Call a tool
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/mcp/test", bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"allowed_tool"}}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("tools/call failed: %d", w.Code)
	}

	// 5. Check analytics
	time.Sleep(100 * time.Millisecond) // Wait for logging

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/analytics/usage?period=24h", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("analytics failed: %d", w.Code)
	}

	// 6. Verify events were logged
	var count int
	err := testDB.QueryRow("SELECT COUNT(*) FROM events").Scan(&count)
	if err != nil {
		t.Fatalf("Query events: %v", err)
	}
	if count < 2 {
		t.Errorf("expected at least 2 events, got %d", count)
	}
}
