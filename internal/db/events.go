package db

import (
	"context"
	"time"
)

// EventLogger provides a high-level interface for logging events
type EventLogger struct {
	db *DB
}

// NewEventLogger creates a new event logger
func NewEventLogger(db *DB) *EventLogger {
	return &EventLogger{db: db}
}

// LogRequest logs an MCP request with timing
func (l *EventLogger) LogRequest(ctx context.Context, req RequestLog) error {
	metadata := req.Metadata
	if metadata == "" {
		metadata = "{}"
	}
	event := &Event{
		UserID:       req.UserID,
		Namespace:    req.Namespace,
		Method:       req.Method,
		ToolName:     req.ToolName,
		RequestSize:  req.RequestSize,
		ResponseSize: req.ResponseSize,
		LatencyMs:    float64(req.Latency.Milliseconds()),
		StatusCode:   req.StatusCode,
		ErrorMessage: req.Error,
		Metadata:     metadata,
	}
	return l.db.LogEvent(ctx, event)
}

// RequestLog contains request details for logging
type RequestLog struct {
	UserID       string
	Namespace    string
	Method       string
	ToolName     string
	RequestSize  int
	ResponseSize int
	Latency      time.Duration
	StatusCode   int
	Error        string
	Metadata     string
}

// LogToolInvocation is a convenience method for tool calls
func (l *EventLogger) LogToolInvocation(ctx context.Context, userID, namespace, toolName string, latency time.Duration, statusCode int, err error) error {
	errStr := ""
	if err != nil {
		errStr = err.Error()
	}

	return l.LogRequest(ctx, RequestLog{
		UserID:     userID,
		Namespace:  namespace,
		Method:     "tools/call",
		ToolName:   toolName,
		Latency:    latency,
		StatusCode: statusCode,
		Error:      errStr,
	})
}

// LogListTools logs a tools/list request
func (l *EventLogger) LogListTools(ctx context.Context, userID, namespace string, latency time.Duration, statusCode int) error {
	return l.LogRequest(ctx, RequestLog{
		UserID:     userID,
		Namespace:  namespace,
		Method:     "tools/list",
		Latency:    latency,
		StatusCode: statusCode,
	})
}
