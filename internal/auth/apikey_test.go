package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sekoudoumbouya/mcp-gateway/internal/config"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestNewMiddleware(t *testing.T) {
	cfg := &config.Config{}
	m := NewMiddleware(cfg)

	if m == nil {
		t.Fatal("NewMiddleware() returned nil")
	}
	if m.config != cfg {
		t.Error("NewMiddleware() config not set correctly")
	}
}

func TestAuthenticate_AuthDisabled(t *testing.T) {
	cfg := &config.Config{
		Auth: config.AuthConfig{
			Enabled: false,
		},
	}
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", nil)

	// Call authenticate middleware
	handlerCalled := false
	m.Authenticate()(c)
	if !c.IsAborted() {
		handlerCalled = true
	}

	if !handlerCalled {
		t.Error("handler should be called when auth is disabled")
	}

	// Check user_id is set to anonymous
	userID, exists := c.Get("user_id")
	if !exists || userID != "anonymous" {
		t.Errorf("user_id = %v, want 'anonymous'", userID)
	}
}

func TestAuthenticate_MissingAuthHeader(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", nil)

	m.Authenticate()(c)

	if !c.IsAborted() {
		t.Error("request should be aborted without auth header")
	}
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusUnauthorized)
	}

	// Check error response
	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	if resp["jsonrpc"] != "2.0" {
		t.Errorf("jsonrpc = %v, want 2.0", resp["jsonrpc"])
	}
}

func TestAuthenticate_InvalidAPIKey(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", nil)
	c.Request.Header.Set("Authorization", "invalid-key")

	m.Authenticate()(c)

	if !c.IsAborted() {
		t.Error("request should be aborted with invalid API key")
	}
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestAuthenticate_ValidAPIKey(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", nil)
	c.Request.Header.Set("Authorization", "test-key-123")

	m.Authenticate()(c)

	if c.IsAborted() {
		t.Error("request should not be aborted with valid API key")
	}

	// Check user context is set
	userID, _ := c.Get("user_id")
	if userID != "test-user" {
		t.Errorf("user_id = %v, want 'test-user'", userID)
	}

	apiKey, _ := c.Get("api_key")
	if apiKey != "test-key-123" {
		t.Errorf("api_key = %v, want 'test-key-123'", apiKey)
	}
}

func TestAuthenticate_BearerToken(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test", nil)
	c.Request.Header.Set("Authorization", "Bearer test-key-123")

	m.Authenticate()(c)

	if c.IsAborted() {
		t.Error("request should not be aborted with valid Bearer token")
	}

	userID, _ := c.Get("user_id")
	if userID != "test-user" {
		t.Errorf("user_id = %v, want 'test-user'", userID)
	}
}

func TestAuthenticate_NamespaceAccess_Allowed(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/test-ns", nil)
	c.Request.Header.Set("Authorization", "limited-key")
	c.Params = gin.Params{{Key: "namespace", Value: "test-ns"}}

	m.Authenticate()(c)

	if c.IsAborted() {
		t.Error("request should not be aborted when namespace is allowed")
	}
}

func TestAuthenticate_NamespaceAccess_Denied(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/other-ns", nil)
	c.Request.Header.Set("Authorization", "limited-key")
	c.Params = gin.Params{{Key: "namespace", Value: "other-ns"}}

	m.Authenticate()(c)

	if !c.IsAborted() {
		t.Error("request should be aborted when namespace access is denied")
	}
	if w.Code != http.StatusForbidden {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestAuthenticate_WildcardNamespace(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/any-ns", nil)
	c.Request.Header.Set("Authorization", "admin-key")
	c.Params = gin.Params{{Key: "namespace", Value: "any-ns"}}

	m.Authenticate()(c)

	if c.IsAborted() {
		t.Error("request should not be aborted with wildcard namespace access")
	}
}

func TestAuthenticate_EmptyNamespaces_AllowAll(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/mcp/any-ns", nil)
	c.Request.Header.Set("Authorization", "test-key-123")
	c.Params = gin.Params{{Key: "namespace", Value: "any-ns"}}

	m.Authenticate()(c)

	if c.IsAborted() {
		t.Error("request should not be aborted when key has no namespace restrictions")
	}
}

func TestRequireNamespace_AuthDisabled(t *testing.T) {
	cfg := &config.Config{
		Auth: config.AuthConfig{Enabled: false},
	}
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)

	m.RequireNamespace("test")(c)

	if c.IsAborted() {
		t.Error("request should not be aborted when auth is disabled")
	}
}

func TestRequireNamespace_NotAuthenticated(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	// No api_key set in context

	m.RequireNamespace("test")(c)

	if !c.IsAborted() {
		t.Error("request should be aborted when not authenticated")
	}
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestRequireNamespace_InvalidAPIKey(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Set("api_key", "invalid-key")

	m.RequireNamespace("test")(c)

	if !c.IsAborted() {
		t.Error("request should be aborted with invalid API key")
	}
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestRequireNamespace_Allowed(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Set("api_key", "limited-key")

	m.RequireNamespace("test-ns")(c)

	if c.IsAborted() {
		t.Error("request should not be aborted when namespace is allowed")
	}
}

func TestRequireNamespace_Denied(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Set("api_key", "limited-key")

	m.RequireNamespace("other-ns")(c)

	if !c.IsAborted() {
		t.Error("request should be aborted when namespace is denied")
	}
	if w.Code != http.StatusForbidden {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestRequireNamespace_Wildcard(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Set("api_key", "admin-key")

	m.RequireNamespace("any-namespace")(c)

	if c.IsAborted() {
		t.Error("request should not be aborted with wildcard access")
	}
}

func TestRequireNamespace_NoRestrictions(t *testing.T) {
	cfg := setupTestAuthConfig()
	m := NewMiddleware(cfg)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Set("api_key", "test-key-123")

	m.RequireNamespace("any-namespace")(c)

	if c.IsAborted() {
		t.Error("request should not be aborted when no namespace restrictions")
	}
}

// Helper to create test auth config
func setupTestAuthConfig() *config.Config {
	return &config.Config{
		Auth: config.AuthConfig{
			Enabled: true,
			APIKeys: map[string]config.APIKey{
				"test-key-123": {
					UserID:      "test-user",
					Description: "Test API key",
					Namespaces:  []string{}, // All namespaces allowed
				},
				"limited-key": {
					UserID:      "limited-user",
					Description: "Limited access key",
					Namespaces:  []string{"test-ns"},
				},
				"admin-key": {
					UserID:      "admin",
					Description: "Admin key",
					Namespaces:  []string{"*"},
				},
			},
		},
	}
}
