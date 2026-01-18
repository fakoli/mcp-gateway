package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sekoudoumbouya/mcp-gateway/internal/config"
	"github.com/sekoudoumbouya/mcp-gateway/internal/db"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestNewHandler(t *testing.T) {
	router := mustCreateRouter(t)
	handler := NewHandler(router, nil)

	if handler == nil {
		t.Fatal("NewHandler() returned nil")
	}
	if handler.router != router {
		t.Error("NewHandler() router not set correctly")
	}
	if handler.httpClient == nil {
		t.Error("NewHandler() httpClient is nil")
	}
}

func TestHealthCheck(t *testing.T) {
	router := mustCreateRouter(t)
	handler := NewHandler(router, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/health", nil)

	handler.HealthCheck(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp["status"] != "healthy" {
		t.Errorf("status = %v, want 'healthy'", resp["status"])
	}
	if _, ok := resp["time"]; !ok {
		t.Error("response missing 'time' field")
	}
}

func TestListNamespaces(t *testing.T) {
	router := mustCreateRouter(t)
	handler := NewHandler(router, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/namespaces", nil)

	handler.ListNamespaces(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	namespaces, ok := resp["namespaces"].([]interface{})
	if !ok {
		t.Fatal("response missing 'namespaces' array")
	}

	if len(namespaces) != 2 {
		t.Errorf("len(namespaces) = %d, want %d", len(namespaces), 2)
	}

	// Check that namespaces contain expected fields
	for _, ns := range namespaces {
		nsMap, ok := ns.(map[string]interface{})
		if !ok {
			t.Fatal("namespace is not a map")
		}
		if _, ok := nsMap["name"]; !ok {
			t.Error("namespace missing 'name' field")
		}
		if _, ok := nsMap["description"]; !ok {
			t.Error("namespace missing 'description' field")
		}
	}
}

func TestHandleMCP_UnknownNamespace(t *testing.T) {
	router := mustCreateRouter(t)
	handler := NewHandler(router, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/unknown", strings.NewReader(`{"jsonrpc":"2.0","method":"test"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "namespace", Value: "unknown"}}

	handler.HandleMCP(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusNotFound)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp["jsonrpc"] != "2.0" {
		t.Errorf("jsonrpc = %v, want '2.0'", resp["jsonrpc"])
	}

	errObj, ok := resp["error"].(map[string]interface{})
	if !ok {
		t.Fatal("response missing error object")
	}
	if errObj["code"] != float64(-32600) {
		t.Errorf("error code = %v, want -32600", errObj["code"])
	}
}

func TestHandleMCP_InvalidJSON(t *testing.T) {
	router := mustCreateRouter(t)
	handler := NewHandler(router, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(`not valid json`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "namespace", Value: "test"}}

	handler.HandleMCP(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusBadRequest)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	errObj, ok := resp["error"].(map[string]interface{})
	if !ok {
		t.Fatal("response missing error object")
	}
	if errObj["code"] != float64(-32700) {
		t.Errorf("error code = %v, want -32700", errObj["code"])
	}
}

func TestHandleMCP_ToolNotAllowed(t *testing.T) {
	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"restricted": {
				URL:          "http://localhost:3000/mcp",
				AllowedTools: []string{"allowed_tool"},
			},
		},
	}
	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	testDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer testDB.Close()
	eventLogger := db.NewEventLogger(testDB)
	handler := NewHandler(router, eventLogger)

	reqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"forbidden_tool"}}`

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/restricted", strings.NewReader(reqBody))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "namespace", Value: "restricted"}}
	c.Set("user_id", "test-user")

	handler.HandleMCP(c)

	if w.Code != http.StatusForbidden {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusForbidden)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	errObj, ok := resp["error"].(map[string]interface{})
	if !ok {
		t.Fatal("response missing error object")
	}
	msg, _ := errObj["message"].(string)
	if !strings.Contains(msg, "Tool not allowed") {
		t.Errorf("error message = %q, want containing 'Tool not allowed'", msg)
	}
}

func TestHandleMCP_ProxyToServer(t *testing.T) {
	// Create a mock MCP server
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request was forwarded
		if r.Method != http.MethodPost {
			t.Errorf("mock server received method = %s, want POST", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("mock server received Content-Type = %s, want application/json", r.Header.Get("Content-Type"))
		}

		// Return a mock response
		resp := map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      1,
			"result": map[string]interface{}{
				"tools": []interface{}{
					map[string]interface{}{
						"name":        "test_tool",
						"description": "A test tool",
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer mockServer.Close()

	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"test": {
				URL: mockServer.URL,
			},
		},
	}
	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	testDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer testDB.Close()
	eventLogger := db.NewEventLogger(testDB)
	handler := NewHandler(router, eventLogger)

	reqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(reqBody))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "namespace", Value: "test"}}
	c.Set("user_id", "test-user")

	handler.HandleMCP(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp["jsonrpc"] != "2.0" {
		t.Errorf("jsonrpc = %v, want '2.0'", resp["jsonrpc"])
	}
	if resp["id"] != float64(1) {
		t.Errorf("id = %v, want 1", resp["id"])
	}
	if resp["result"] == nil {
		t.Error("response missing result")
	}
}

func TestHandleMCP_ServerError(t *testing.T) {
	// Create a mock server that returns an error
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		resp := map[string]interface{}{
			"jsonrpc": "2.0",
			"error": map[string]interface{}{
				"code":    -32000,
				"message": "Internal error",
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer mockServer.Close()

	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"test": {
				URL: mockServer.URL,
			},
		},
	}
	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	testDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer testDB.Close()
	eventLogger := db.NewEventLogger(testDB)
	handler := NewHandler(router, eventLogger)

	reqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(reqBody))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "namespace", Value: "test"}}

	handler.HandleMCP(c)

	// Server returns 500, but gateway should forward it
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestHandleMCP_SSE(t *testing.T) {
	// Create a mock server that returns SSE
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check Accept header
		if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			t.Error("mock server did not receive SSE Accept header")
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{}}\n\n"))
	}))
	defer mockServer.Close()

	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"test": {
				URL: mockServer.URL,
			},
		},
	}
	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	testDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer testDB.Close()
	eventLogger := db.NewEventLogger(testDB)
	handler := NewHandler(router, eventLogger)

	reqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"long_running_tool"}}`

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(reqBody))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Accept", "text/event-stream")
	c.Params = gin.Params{{Key: "namespace", Value: "test"}}

	handler.HandleMCP(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	contentType := w.Header().Get("Content-Type")
	if contentType != "text/event-stream" {
		t.Errorf("Content-Type = %s, want text/event-stream", contentType)
	}
}

func TestHandleMCP_AnonymousUser(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      1,
			"result":  map[string]interface{}{},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer mockServer.Close()

	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"test": {
				URL: mockServer.URL,
			},
		},
	}
	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	testDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer testDB.Close()
	eventLogger := db.NewEventLogger(testDB)
	handler := NewHandler(router, eventLogger)

	reqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", strings.NewReader(reqBody))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "namespace", Value: "test"}}
	// No user_id set - should default to anonymous

	handler.HandleMCP(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	// Verify anonymous user was logged
	var userID string
	err = testDB.QueryRow("SELECT user_id FROM events LIMIT 1").Scan(&userID)
	if err != nil {
		t.Fatalf("Query event: %v", err)
	}
	if userID != "anonymous" {
		t.Errorf("logged user_id = %q, want 'anonymous'", userID)
	}
}

func TestExtractToolName(t *testing.T) {
	router := mustCreateRouter(t)
	handler := NewHandler(router, nil)

	tests := []struct {
		name     string
		request  MCPRequest
		wantTool string
	}{
		{
			name: "tools/call with name",
			request: MCPRequest{
				Method: "tools/call",
				Params: json.RawMessage(`{"name":"test_tool","arguments":{}}`),
			},
			wantTool: "test_tool",
		},
		{
			name: "tools/list - no tool name",
			request: MCPRequest{
				Method: "tools/list",
			},
			wantTool: "",
		},
		{
			name: "tools/call without name",
			request: MCPRequest{
				Method: "tools/call",
				Params: json.RawMessage(`{"arguments":{}}`),
			},
			wantTool: "",
		},
		{
			name: "tools/call with invalid params",
			request: MCPRequest{
				Method: "tools/call",
				Params: json.RawMessage(`invalid`),
			},
			wantTool: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := handler.extractToolName(tt.request)
			if got != tt.wantTool {
				t.Errorf("extractToolName() = %q, want %q", got, tt.wantTool)
			}
		})
	}
}

func TestSendError(t *testing.T) {
	router := mustCreateRouter(t)
	handler := NewHandler(router, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)

	handler.sendError(c, "test-id", -32000, "Test error message")

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp["jsonrpc"] != "2.0" {
		t.Errorf("jsonrpc = %v, want '2.0'", resp["jsonrpc"])
	}
	if resp["id"] != "test-id" {
		t.Errorf("id = %v, want 'test-id'", resp["id"])
	}

	errObj, ok := resp["error"].(map[string]interface{})
	if !ok {
		t.Fatal("response missing error object")
	}
	if errObj["code"] != float64(-32000) {
		t.Errorf("error code = %v, want -32000", errObj["code"])
	}
	if errObj["message"] != "Test error message" {
		t.Errorf("error message = %v, want 'Test error message'", errObj["message"])
	}
}

// Helper function to create a test router
func mustCreateRouter(t *testing.T) *Router {
	t.Helper()

	cfg := &config.Config{
		Namespaces: map[string]config.NamespaceConfig{
			"test": {
				URL:         "http://localhost:3001/mcp",
				Description: "Test server",
			},
			"search": {
				URL:         "http://localhost:3002/mcp",
				Description: "Search server",
			},
		},
	}

	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}

	return router
}
