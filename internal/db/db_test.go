package db

import (
	"context"
	"testing"
	"time"
)

func TestOpen(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	// Verify database is functional
	if err := db.Ping(); err != nil {
		t.Errorf("Ping() error = %v", err)
	}
}

func TestOpen_InvalidPath(t *testing.T) {
	// Try to open a database in a nonexistent directory
	_, err := Open("/nonexistent/path/to/database.duckdb")
	if err == nil {
		t.Error("Open() expected error for invalid path, got nil")
	}
}

func TestInitSchema(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	// Check that events table exists
	var count int
	err = db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'events'").Scan(&count)
	if err != nil {
		t.Fatalf("Query events table: %v", err)
	}
	if count != 1 {
		t.Errorf("events table count = %d, want 1", count)
	}

	// Check that metrics_hourly table exists
	err = db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'metrics_hourly'").Scan(&count)
	if err != nil {
		t.Fatalf("Query metrics_hourly table: %v", err)
	}
	if count != 1 {
		t.Errorf("metrics_hourly table count = %d, want 1", count)
	}

	// Check that audit_log table exists
	err = db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'audit_log'").Scan(&count)
	if err != nil {
		t.Fatalf("Query audit_log table: %v", err)
	}
	if count != 1 {
		t.Errorf("audit_log table count = %d, want 1", count)
	}
}

func TestLogEvent(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	event := &Event{
		UserID:       "test-user",
		Namespace:    "test-ns",
		Method:       "tools/call",
		ToolName:     "read_file",
		RequestSize:  100,
		ResponseSize: 500,
		LatencyMs:    25.5,
		StatusCode:   200,
		ErrorMessage: "",
		Metadata:     `{"key": "value"}`,
	}

	err = db.LogEvent(ctx, event)
	if err != nil {
		t.Fatalf("LogEvent() error = %v", err)
	}

	// Verify event was logged
	var (
		userID    string
		namespace string
		method    string
		toolName  string
	)
	err = db.QueryRow(`
		SELECT user_id, namespace, method, tool_name
		FROM events
		WHERE user_id = 'test-user'
	`).Scan(&userID, &namespace, &method, &toolName)
	if err != nil {
		t.Fatalf("Query event: %v", err)
	}

	if userID != "test-user" {
		t.Errorf("user_id = %q, want %q", userID, "test-user")
	}
	if namespace != "test-ns" {
		t.Errorf("namespace = %q, want %q", namespace, "test-ns")
	}
	if method != "tools/call" {
		t.Errorf("method = %q, want %q", method, "tools/call")
	}
	if toolName != "read_file" {
		t.Errorf("tool_name = %q, want %q", toolName, "read_file")
	}
}

func TestLogEvent_WithError(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	event := &Event{
		UserID:       "test-user",
		Namespace:    "test-ns",
		Method:       "tools/call",
		ToolName:     "bad_tool",
		StatusCode:   500,
		ErrorMessage: "tool execution failed",
		Metadata:     `{}`,
	}

	err = db.LogEvent(ctx, event)
	if err != nil {
		t.Fatalf("LogEvent() error = %v", err)
	}

	// Verify error was logged
	var errorMsg string
	err = db.QueryRow(`
		SELECT error_message
		FROM events
		WHERE tool_name = 'bad_tool'
	`).Scan(&errorMsg)
	if err != nil {
		t.Fatalf("Query event: %v", err)
	}

	if errorMsg != "tool execution failed" {
		t.Errorf("error_message = %q, want %q", errorMsg, "tool execution failed")
	}
}

func TestLogAudit(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	audit := &AuditEntry{
		UserID:   "test-user",
		Action:   "tool_invocation",
		Resource: "filesystem/read_file",
		Decision: "allowed",
		Reason:   "user has access",
		Metadata: `{"path": "/tmp/test.txt"}`,
	}

	err = db.LogAudit(ctx, audit)
	if err != nil {
		t.Fatalf("LogAudit() error = %v", err)
	}

	// Verify audit entry was logged
	var (
		userID   string
		action   string
		resource string
		decision string
	)
	err = db.QueryRow(`
		SELECT user_id, action, resource, decision
		FROM audit_log
		WHERE user_id = 'test-user'
	`).Scan(&userID, &action, &resource, &decision)
	if err != nil {
		t.Fatalf("Query audit: %v", err)
	}

	if userID != "test-user" {
		t.Errorf("user_id = %q, want %q", userID, "test-user")
	}
	if action != "tool_invocation" {
		t.Errorf("action = %q, want %q", action, "tool_invocation")
	}
	if resource != "filesystem/read_file" {
		t.Errorf("resource = %q, want %q", resource, "filesystem/read_file")
	}
	if decision != "allowed" {
		t.Errorf("decision = %q, want %q", decision, "allowed")
	}
}

func TestEventLogger(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	logger := NewEventLogger(db)
	if logger == nil {
		t.Fatal("NewEventLogger() returned nil")
	}

	ctx := context.Background()

	// Test LogRequest
	err = logger.LogRequest(ctx, RequestLog{
		UserID:       "user1",
		Namespace:    "ns1",
		Method:       "tools/list",
		RequestSize:  50,
		ResponseSize: 1000,
		Latency:      100 * time.Millisecond,
		StatusCode:   200,
		Metadata:     `{}`,
	})
	if err != nil {
		t.Fatalf("LogRequest() error = %v", err)
	}

	// Verify event was logged
	var latencyMs float64
	err = db.QueryRow(`
		SELECT latency_ms FROM events WHERE user_id = 'user1'
	`).Scan(&latencyMs)
	if err != nil {
		t.Fatalf("Query event: %v", err)
	}
	if latencyMs != 100.0 {
		t.Errorf("latency_ms = %f, want %f", latencyMs, 100.0)
	}
}

func TestEventLogger_LogToolInvocation(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	logger := NewEventLogger(db)
	ctx := context.Background()

	// Test without error
	err = logger.LogToolInvocation(ctx, "user1", "ns1", "test_tool", 50*time.Millisecond, 200, nil)
	if err != nil {
		t.Fatalf("LogToolInvocation() error = %v", err)
	}

	var toolName, method, errorMsg string
	err = db.QueryRow(`
		SELECT tool_name, method, error_message FROM events WHERE tool_name = 'test_tool'
	`).Scan(&toolName, &method, &errorMsg)
	if err != nil {
		t.Fatalf("Query event: %v", err)
	}
	if toolName != "test_tool" {
		t.Errorf("tool_name = %q, want %q", toolName, "test_tool")
	}
	if method != "tools/call" {
		t.Errorf("method = %q, want %q", method, "tools/call")
	}
	if errorMsg != "" {
		t.Errorf("error_message = %q, want empty", errorMsg)
	}
}

func TestEventLogger_LogToolInvocation_WithError(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	logger := NewEventLogger(db)
	ctx := context.Background()

	testErr := &testError{msg: "tool failed"}
	err = logger.LogToolInvocation(ctx, "user1", "ns1", "failing_tool", 10*time.Millisecond, 500, testErr)
	if err != nil {
		t.Fatalf("LogToolInvocation() error = %v", err)
	}

	var errorMsg string
	err = db.QueryRow(`
		SELECT error_message FROM events WHERE tool_name = 'failing_tool'
	`).Scan(&errorMsg)
	if err != nil {
		t.Fatalf("Query event: %v", err)
	}
	if errorMsg != "tool failed" {
		t.Errorf("error_message = %q, want %q", errorMsg, "tool failed")
	}
}

func TestEventLogger_LogListTools(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	logger := NewEventLogger(db)
	ctx := context.Background()

	err = logger.LogListTools(ctx, "user1", "ns1", 25*time.Millisecond, 200)
	if err != nil {
		t.Fatalf("LogListTools() error = %v", err)
	}

	var method string
	err = db.QueryRow(`
		SELECT method FROM events WHERE user_id = 'user1'
	`).Scan(&method)
	if err != nil {
		t.Fatalf("Query event: %v", err)
	}
	if method != "tools/list" {
		t.Errorf("method = %q, want %q", method, "tools/list")
	}
}

func TestDB_Concurrency(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	done := make(chan bool)

	// Run concurrent writes
	for i := 0; i < 5; i++ {
		go func(id int) {
			for j := 0; j < 20; j++ {
				event := &Event{
					UserID:     "user" + string(rune('0'+id)),
					Namespace:  "ns",
					Method:     "test",
					StatusCode: 200,
					Metadata:   `{}`,
				}
				db.LogEvent(ctx, event)
			}
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 5; i++ {
		<-done
	}

	// Verify all events were logged
	var count int
	err = db.QueryRow("SELECT COUNT(*) FROM events").Scan(&count)
	if err != nil {
		t.Fatalf("Query count: %v", err)
	}
	if count != 100 {
		t.Errorf("event count = %d, want %d", count, 100)
	}
}

// testError is a simple error type for testing
type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}
