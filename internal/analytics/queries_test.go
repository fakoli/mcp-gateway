package analytics

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/marcboeker/go-duckdb"
)

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("duckdb", ":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	// Create events table matching the schema in db/duckdb.go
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

func insertTestEvent(t *testing.T, db *sql.DB, userID, namespace, method, toolName string, latencyMs float64, errorMsg string) {
	t.Helper()

	_, err := db.Exec(`
		INSERT INTO events (user_id, namespace, method, tool_name, request_size, response_size, latency_ms, status_code, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, userID, namespace, method, toolName, 100, 500, latencyMs, 200, errorMsg)
	if err != nil {
		t.Fatalf("Insert event: %v", err)
	}
}

func TestNewService(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	service := NewService(db)
	if service == nil {
		t.Fatal("NewService() returned nil")
	}
}

func TestGetUsageByUser(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool1", 50.0, "")
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool2", 100.0, "")
	insertTestEvent(t, db, "user1", "ns2", "tools/list", "", 25.0, "")
	insertTestEvent(t, db, "user2", "ns1", "tools/call", "tool1", 75.0, "error")

	service := NewService(db)
	ctx := context.Background()

	results, err := service.GetUsageByUser(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("GetUsageByUser() error = %v", err)
	}

	if len(results) == 0 {
		t.Fatal("GetUsageByUser() returned empty results")
	}

	// Check user1, ns1 stats
	var user1ns1 *UsageStats
	for i := range results {
		if results[i].UserID == "user1" && results[i].Namespace == "ns1" {
			user1ns1 = &results[i]
			break
		}
	}

	if user1ns1 == nil {
		t.Fatal("user1/ns1 not found in results")
	}

	if user1ns1.RequestCount != 2 {
		t.Errorf("user1/ns1 RequestCount = %d, want %d", user1ns1.RequestCount, 2)
	}

	// Check user2 with error
	var user2 *UsageStats
	for i := range results {
		if results[i].UserID == "user2" {
			user2 = &results[i]
			break
		}
	}

	if user2 == nil {
		t.Fatal("user2 not found in results")
	}

	if user2.ErrorCount != 1 {
		t.Errorf("user2 ErrorCount = %d, want %d", user2.ErrorCount, 1)
	}
}

func TestGetUsageByTool(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "read_file", 50.0, "")
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "read_file", 60.0, "")
	insertTestEvent(t, db, "user2", "ns1", "tools/call", "write_file", 100.0, "")
	insertTestEvent(t, db, "user1", "ns1", "tools/list", "", 25.0, "") // No tool name

	service := NewService(db)
	ctx := context.Background()

	results, err := service.GetUsageByTool(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("GetUsageByTool() error = %v", err)
	}

	if len(results) != 2 {
		t.Errorf("GetUsageByTool() returned %d results, want 2", len(results))
	}

	// Check read_file stats
	var readFile *UsageStats
	for i := range results {
		if results[i].ToolName == "read_file" {
			readFile = &results[i]
			break
		}
	}

	if readFile == nil {
		t.Fatal("read_file not found in results")
	}

	if readFile.RequestCount != 2 {
		t.Errorf("read_file RequestCount = %d, want %d", readFile.RequestCount, 2)
	}
}

func TestGetToolPopularity(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data - tool1 used by 2 users, tool2 by 1 user
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool1", 50.0, "")
	insertTestEvent(t, db, "user2", "ns1", "tools/call", "tool1", 60.0, "")
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool1", 70.0, "error")
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool2", 100.0, "")

	service := NewService(db)
	ctx := context.Background()

	results, err := service.GetToolPopularity(ctx, 24*time.Hour, 10)
	if err != nil {
		t.Fatalf("GetToolPopularity() error = %v", err)
	}

	if len(results) != 2 {
		t.Errorf("GetToolPopularity() returned %d results, want 2", len(results))
	}

	// tool1 should be first (more invocations)
	if results[0].ToolName != "tool1" {
		t.Errorf("First tool = %q, want 'tool1'", results[0].ToolName)
	}
	if results[0].Invocations != 3 {
		t.Errorf("tool1 Invocations = %d, want %d", results[0].Invocations, 3)
	}
	if results[0].UniqueUsers != 2 {
		t.Errorf("tool1 UniqueUsers = %d, want %d", results[0].UniqueUsers, 2)
	}
	// 1 error out of 3 = ~0.33 error rate
	if results[0].ErrorRate < 0.3 || results[0].ErrorRate > 0.4 {
		t.Errorf("tool1 ErrorRate = %f, want ~0.33", results[0].ErrorRate)
	}
}

func TestGetToolPopularity_Limit(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert many tools
	for i := 0; i < 10; i++ {
		insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool"+string(rune('0'+i)), 50.0, "")
	}

	service := NewService(db)
	ctx := context.Background()

	results, err := service.GetToolPopularity(ctx, 24*time.Hour, 5)
	if err != nil {
		t.Fatalf("GetToolPopularity() error = %v", err)
	}

	if len(results) != 5 {
		t.Errorf("GetToolPopularity() with limit=5 returned %d results, want 5", len(results))
	}
}

func TestGetRequestTimeSeries(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data
	for i := 0; i < 5; i++ {
		insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool1", 50.0, "")
	}

	service := NewService(db)
	ctx := context.Background()

	results, err := service.GetRequestTimeSeries(ctx, 24*time.Hour, time.Hour)
	if err != nil {
		t.Fatalf("GetRequestTimeSeries() error = %v", err)
	}

	if len(results) == 0 {
		t.Fatal("GetRequestTimeSeries() returned empty results")
	}

	// All events should be in the same bucket (created at the same time)
	total := float64(0)
	for _, point := range results {
		total += point.Value
	}

	if total != 5 {
		t.Errorf("total requests = %f, want 5", total)
	}
}

func TestGetUserStats(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	// Insert test data
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool1", 50.0, "")
	insertTestEvent(t, db, "user1", "ns2", "tools/call", "tool2", 100.0, "")
	insertTestEvent(t, db, "user1", "ns1", "tools/call", "tool3", 150.0, "error")
	insertTestEvent(t, db, "user2", "ns1", "tools/call", "tool1", 75.0, "")

	service := NewService(db)
	ctx := context.Background()

	stats, err := service.GetUserStats(ctx, "user1", 24*time.Hour)
	if err != nil {
		t.Fatalf("GetUserStats() error = %v", err)
	}

	if stats == nil {
		t.Fatal("GetUserStats() returned nil for existing user")
	}

	if stats.UserID != "user1" {
		t.Errorf("UserID = %q, want %q", stats.UserID, "user1")
	}
	if stats.RequestCount != 3 {
		t.Errorf("RequestCount = %d, want %d", stats.RequestCount, 3)
	}
	if stats.ErrorCount != 1 {
		t.Errorf("ErrorCount = %d, want %d", stats.ErrorCount, 1)
	}
	// Average latency: (50 + 100 + 150) / 3 = 100
	if stats.AvgLatencyMs != 100.0 {
		t.Errorf("AvgLatencyMs = %f, want %f", stats.AvgLatencyMs, 100.0)
	}
}

func TestGetUserStats_NotFound(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	service := NewService(db)
	ctx := context.Background()

	stats, err := service.GetUserStats(ctx, "nonexistent", 24*time.Hour)
	if err != nil {
		t.Fatalf("GetUserStats() error = %v", err)
	}

	if stats != nil {
		t.Error("GetUserStats() should return nil for nonexistent user")
	}
}

func TestFormatInterval(t *testing.T) {
	tests := []struct {
		name     string
		duration time.Duration
		want     string
	}{
		{
			name:     "days",
			duration: 7 * 24 * time.Hour,
			want:     "7 days",
		},
		{
			name:     "one day",
			duration: 24 * time.Hour,
			want:     "1 days",
		},
		{
			name:     "hours",
			duration: 12 * time.Hour,
			want:     "12 hours",
		},
		{
			name:     "one hour",
			duration: time.Hour,
			want:     "1 hours",
		},
		{
			name:     "minutes",
			duration: 30 * time.Minute,
			want:     "30 minutes",
		},
		{
			name:     "one minute",
			duration: time.Minute,
			want:     "1 minutes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatInterval(tt.duration)
			if got != tt.want {
				t.Errorf("formatInterval() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEmptyResults(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	service := NewService(db)
	ctx := context.Background()

	// Test with no data
	users, err := service.GetUsageByUser(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("GetUsageByUser() error = %v", err)
	}
	if len(users) != 0 {
		t.Errorf("GetUsageByUser() with no data = %d results, want 0", len(users))
	}

	tools, err := service.GetUsageByTool(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("GetUsageByTool() error = %v", err)
	}
	if len(tools) != 0 {
		t.Errorf("GetUsageByTool() with no data = %d results, want 0", len(tools))
	}

	popularity, err := service.GetToolPopularity(ctx, 24*time.Hour, 10)
	if err != nil {
		t.Fatalf("GetToolPopularity() error = %v", err)
	}
	if len(popularity) != 0 {
		t.Errorf("GetToolPopularity() with no data = %d results, want 0", len(popularity))
	}

	timeSeries, err := service.GetRequestTimeSeries(ctx, 24*time.Hour, time.Hour)
	if err != nil {
		t.Fatalf("GetRequestTimeSeries() error = %v", err)
	}
	if len(timeSeries) != 0 {
		t.Errorf("GetRequestTimeSeries() with no data = %d results, want 0", len(timeSeries))
	}
}
