package db

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	_ "github.com/marcboeker/go-duckdb"
)

// DB wraps a DuckDB connection with helper methods
type DB struct {
	*sql.DB
	mu sync.RWMutex
}

// Open creates a new DuckDB connection
func Open(path string) (*DB, error) {
	db, err := sql.Open("duckdb", path)
	if err != nil {
		return nil, fmt.Errorf("opening duckdb: %w", err)
	}

	// Test connection
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("pinging duckdb: %w", err)
	}

	d := &DB{DB: db}

	// Initialize schema
	if err := d.initSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("initializing schema: %w", err)
	}

	return d, nil
}

func (d *DB) initSchema() error {
	schema := `
		-- Events table for logging all MCP requests
		CREATE TABLE IF NOT EXISTS events (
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
		);

		-- Index for common query patterns
		CREATE INDEX IF NOT EXISTS idx_events_user_ts ON events(user_id, timestamp);
		CREATE INDEX IF NOT EXISTS idx_events_namespace_ts ON events(namespace, timestamp);
		CREATE INDEX IF NOT EXISTS idx_events_tool_ts ON events(tool_name, timestamp);

		-- Metrics aggregation table (materialized for performance)
		CREATE TABLE IF NOT EXISTS metrics_hourly (
			hour            TIMESTAMP,
			user_id         VARCHAR,
			namespace       VARCHAR,
			tool_name       VARCHAR,
			request_count   BIGINT,
			total_latency   DOUBLE,
			error_count     BIGINT,
			total_request_size  BIGINT,
			total_response_size BIGINT,
			PRIMARY KEY (hour, user_id, namespace, tool_name)
		);

		-- Audit trail for authorization decisions
		CREATE TABLE IF NOT EXISTS audit_log (
			id              VARCHAR PRIMARY KEY DEFAULT gen_random_uuid()::VARCHAR,
			timestamp       TIMESTAMP DEFAULT current_timestamp,
			user_id         VARCHAR NOT NULL,
			action          VARCHAR NOT NULL,
			resource        VARCHAR NOT NULL,
			decision        VARCHAR NOT NULL,
			reason          VARCHAR,
			metadata        JSON
		);
		CREATE INDEX IF NOT EXISTS idx_audit_user_ts ON audit_log(user_id, timestamp);
	`

	_, err := d.Exec(schema)
	return err
}

// LogEvent logs an MCP request event
func (d *DB) LogEvent(ctx context.Context, event *Event) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	_, err := d.ExecContext(ctx, `
		INSERT INTO events (user_id, namespace, method, tool_name, request_size, response_size, latency_ms, status_code, error_message, metadata)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, event.UserID, event.Namespace, event.Method, event.ToolName, event.RequestSize, event.ResponseSize, event.LatencyMs, event.StatusCode, event.ErrorMessage, event.Metadata)

	return err
}

// LogAudit logs an authorization decision
func (d *DB) LogAudit(ctx context.Context, audit *AuditEntry) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	_, err := d.ExecContext(ctx, `
		INSERT INTO audit_log (user_id, action, resource, decision, reason, metadata)
		VALUES (?, ?, ?, ?, ?, ?)
	`, audit.UserID, audit.Action, audit.Resource, audit.Decision, audit.Reason, audit.Metadata)

	return err
}

// Event represents an MCP request event
type Event struct {
	UserID       string
	Namespace    string
	Method       string
	ToolName     string
	RequestSize  int
	ResponseSize int
	LatencyMs    float64
	StatusCode   int
	ErrorMessage string
	Metadata     string // JSON
}

// AuditEntry represents an authorization decision
type AuditEntry struct {
	UserID   string
	Action   string
	Resource string
	Decision string
	Reason   string
	Metadata string // JSON
}
