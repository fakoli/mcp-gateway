package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/marcboeker/go-duckdb"
	"github.com/sekoudoumbouya/mcp-gateway/internal/analytics"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("duckdb", ":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	// Create events table
	_, err = db.Exec(`
		CREATE TABLE events (
			id              VARCHAR PRIMARY KEY DEFAULT gen_random_uuid()::VARCHAR,
			timestamp       TIMESTAMP DEFAULT current_timestamp,
			user_id         VARCHAR NOT NULL,
			namespace       VARCHAR NOT NULL,
			method          VARCHAR NOT NULL,
			tool_name       VARCHAR,
			request_size    INTEGER,
			response_size   INTEGER,
			latency_ms      DOUBLE,
			status_code     INTEGER,
			error_message   VARCHAR,
			metadata        JSON
		)
	`)
	if err != nil {
		db.Close()
		t.Fatalf("Create events table: %v", err)
	}

	return db
}

func insertTestEvent(t *testing.T, db *sql.DB, userID, namespace, method, toolName string) {
	t.Helper()

	_, err := db.Exec(`
		INSERT INTO events (user_id, namespace, method, tool_name, request_size, response_size, latency_ms, status_code, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, userID, namespace, method, toolName, 100, 500, 50.0, 200, "")
	if err != nil {
		t.Fatalf("Insert event: %v", err)
	}
}

func TestNewAnalyticsAPI(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	if api == nil {
		t.Fatal("NewAnalyticsAPI() returned nil")
	}
}

func TestRegisterRoutes(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	router := gin.New()
	rg := router.Group("/analytics")
	api.RegisterRoutes(rg)

	// Check that routes are registered
	routes := router.Routes()

	expectedPaths := map[string]bool{
		"/analytics/usage":          false,
		"/analytics/usage/:user_id": false,
		"/analytics/tools":          false,
		"/analytics/timeseries":     false,
	}

	for _, route := range routes {
		if _, ok := expectedPaths[route.Path]; ok {
			expectedPaths[route.Path] = true
		}
	}

	for path, found := range expectedPaths {
		if !found {
			t.Errorf("Route %q not registered", path)
		}
	}
}

func TestGetUsage_ByUser(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool1")
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool2")
	insertTestEvent(t, db, "user2", "ns1", "tools/list", "")

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/analytics/usage?period=24h&group_by=user", nil)

	api.GetUsage(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if _, ok := resp["period"]; !ok {
		t.Error("response missing 'period' field")
	}
	if _, ok := resp["results"]; !ok {
		t.Error("response missing 'results' field")
	}
}

func TestGetUsage_ByTool(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "read_file")
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "write_file")

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/analytics/usage?period=7d&group_by=tool", nil)

	api.GetUsage(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	results, ok := resp["results"].([]interface{})
	if !ok {
		t.Fatal("response 'results' is not an array")
	}

	if len(results) != 2 {
		t.Errorf("results count = %d, want 2", len(results))
	}
}

func TestGetUsage_DefaultPeriod(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/analytics/usage", nil) // No period param

	api.GetUsage(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	// Default period is 7d = 168h
	if resp["period"] != "168h0m0s" {
		t.Errorf("default period = %v, want '168h0m0s'", resp["period"])
	}
}

func TestGetUserUsage(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool1")
	insertTestEvent(t, db, "user1", "ns2", "tools/call", "tool2")

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/analytics/usage/user1?period=24h", nil)
	c.Params = gin.Params{{Key: "user_id", Value: "user1"}}

	api.GetUserUsage(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp["user_id"] != "user1" {
		t.Errorf("user_id = %v, want 'user1'", resp["user_id"])
	}
	if resp["request_count"] != float64(2) {
		t.Errorf("request_count = %v, want 2", resp["request_count"])
	}
}

func TestGetUserUsage_NotFound(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/analytics/usage/nonexistent", nil)
	c.Params = gin.Params{{Key: "user_id", Value: "nonexistent"}}

	api.GetUserUsage(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusNotFound)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if _, ok := resp["error"]; !ok {
		t.Error("response missing 'error' field")
	}
}

func TestGetToolPopularity(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "popular_tool")
	insertTestEvent(t, db, "user2", "ns1", "tools/call", "popular_tool")
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "less_popular")

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/analytics/tools?period=7d&limit=10", nil)

	api.GetToolPopularity(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if _, ok := resp["period"]; !ok {
		t.Error("response missing 'period' field")
	}

	tools, ok := resp["tools"].([]interface{})
	if !ok {
		t.Fatal("response 'tools' is not an array")
	}

	if len(tools) != 2 {
		t.Errorf("tools count = %d, want 2", len(tools))
	}

	// First tool should be most popular
	firstTool, _ := tools[0].(map[string]interface{})
	if firstTool["tool_name"] != "popular_tool" {
		t.Errorf("first tool = %v, want 'popular_tool'", firstTool["tool_name"])
	}
}

func TestGetToolPopularity_Limit(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert many tools
	for i := 0; i < 10; i++ {
		insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool"+string(rune('0'+i)))
	}

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/analytics/tools?limit=5", nil)

	api.GetToolPopularity(c)

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	tools, _ := resp["tools"].([]interface{})
	if len(tools) != 5 {
		t.Errorf("tools count = %d, want 5", len(tools))
	}
}

func TestGetTimeSeries(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data
	for i := 0; i < 5; i++ {
		insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool1")
	}

	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/analytics/timeseries?period=24h&bucket=1h", nil)

	api.GetTimeSeries(c)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if _, ok := resp["period"]; !ok {
		t.Error("response missing 'period' field")
	}
	if _, ok := resp["bucket"]; !ok {
		t.Error("response missing 'bucket' field")
	}
	if _, ok := resp["data"]; !ok {
		t.Error("response missing 'data' field")
	}
}

func TestParsePeriod(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"7d", "168h0m0s"},      // 7 days
		{"24h", "24h0m0s"},      // 24 hours
		{"1h", "1h0m0s"},        // 1 hour
		{"30m", "30m0s"},        // 30 minutes
		{"invalid", "168h0m0s"}, // Default to 7 days
		{"", "168h0m0s"},        // Default to 7 days
		{"x", "168h0m0s"},       // Default to 7 days
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parsePeriod(tt.input)
			if got.String() != tt.want {
				t.Errorf("parsePeriod(%q) = %q, want %q", tt.input, got.String(), tt.want)
			}
		})
	}
}

func TestParseLimit(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"10", 10},
		{"50", 50},
		{"0", 20},      // Invalid, default to 20
		{"-1", 20},     // Invalid, default to 20
		{"1500", 1000}, // Capped at 1000
		{"invalid", 20},
		{"", 20},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parseLimit(tt.input)
			if got != tt.want {
				t.Errorf("parseLimit(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestIntegration_FullFlow(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Setup
	service := analytics.NewService(db)
	api := NewAnalyticsAPI(service)

	router := gin.New()
	rg := router.Group("/analytics")
	api.RegisterRoutes(rg)

	// Insert test data
	for i := 0; i < 10; i++ {
		insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool1")
	}
	for i := 0; i < 5; i++ {
		insertTestEvent(t, db, "user2", "ns2", "tools/call", "tool2")
	}

	// Test /usage
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/analytics/usage?period=24h", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("/usage status code = %d, want %d", w.Code, http.StatusOK)
	}

	// Test /usage/:user_id
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/analytics/usage/user1?period=24h", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("/usage/user1 status code = %d, want %d", w.Code, http.StatusOK)
	}

	// Test /tools
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/analytics/tools?period=24h&limit=10", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("/tools status code = %d, want %d", w.Code, http.StatusOK)
	}

	// Test /timeseries
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/analytics/timeseries?period=24h&bucket=1h", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("/timeseries status code = %d, want %d", w.Code, http.StatusOK)
	}
}
