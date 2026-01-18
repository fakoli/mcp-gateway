package analytics

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Service provides analytics queries against DuckDB
type Service struct {
	db *sql.DB
}

// NewService creates a new analytics service
func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// UsageStats represents usage statistics
type UsageStats struct {
	UserID        string  `json:"user_id"`
	Namespace     string  `json:"namespace"`
	ToolName      string  `json:"tool_name,omitempty"`
	RequestCount  int64   `json:"request_count"`
	ErrorCount    int64   `json:"error_count"`
	AvgLatencyMs  float64 `json:"avg_latency_ms"`
	TotalReqBytes int64   `json:"total_request_bytes"`
	TotalRespBytes int64  `json:"total_response_bytes"`
}

// ToolPopularity represents tool usage ranking
type ToolPopularity struct {
	ToolName     string  `json:"tool_name"`
	Namespace    string  `json:"namespace"`
	Invocations  int64   `json:"invocations"`
	UniqueUsers  int64   `json:"unique_users"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
	ErrorRate    float64 `json:"error_rate"`
}

// TimeSeriesPoint represents a point in time series data
type TimeSeriesPoint struct {
	Timestamp    time.Time `json:"timestamp"`
	Value        float64   `json:"value"`
}

// GetUsageByUser returns usage statistics grouped by user
func (s *Service) GetUsageByUser(ctx context.Context, period time.Duration) ([]UsageStats, error) {
	query := `
		SELECT
			user_id,
			namespace,
			COUNT(*) as request_count,
			SUM(CASE WHEN error_message != '' THEN 1 ELSE 0 END) as error_count,
			AVG(latency_ms) as avg_latency_ms,
			SUM(request_size) as total_req_bytes,
			SUM(response_size) as total_resp_bytes
		FROM events
		WHERE timestamp > current_timestamp::TIMESTAMP - INTERVAL '` + formatInterval(period) + `'
		GROUP BY user_id, namespace
		ORDER BY request_count DESC
	`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []UsageStats
	for rows.Next() {
		var stat UsageStats
		if err := rows.Scan(&stat.UserID, &stat.Namespace, &stat.RequestCount, &stat.ErrorCount, &stat.AvgLatencyMs, &stat.TotalReqBytes, &stat.TotalRespBytes); err != nil {
			return nil, err
		}
		results = append(results, stat)
	}

	return results, rows.Err()
}

// GetUsageByTool returns usage statistics grouped by tool
func (s *Service) GetUsageByTool(ctx context.Context, period time.Duration) ([]UsageStats, error) {
	query := `
		SELECT
			user_id,
			namespace,
			tool_name,
			COUNT(*) as request_count,
			SUM(CASE WHEN error_message != '' THEN 1 ELSE 0 END) as error_count,
			AVG(latency_ms) as avg_latency_ms,
			SUM(request_size) as total_req_bytes,
			SUM(response_size) as total_resp_bytes
		FROM events
		WHERE timestamp > current_timestamp::TIMESTAMP - INTERVAL '` + formatInterval(period) + `'
		  AND tool_name IS NOT NULL AND tool_name != ''
		GROUP BY user_id, namespace, tool_name
		ORDER BY request_count DESC
	`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []UsageStats
	for rows.Next() {
		var stat UsageStats
		if err := rows.Scan(&stat.UserID, &stat.Namespace, &stat.ToolName, &stat.RequestCount, &stat.ErrorCount, &stat.AvgLatencyMs, &stat.TotalReqBytes, &stat.TotalRespBytes); err != nil {
			return nil, err
		}
		results = append(results, stat)
	}

	return results, rows.Err()
}

// GetToolPopularity returns tool popularity ranking
func (s *Service) GetToolPopularity(ctx context.Context, period time.Duration, limit int) ([]ToolPopularity, error) {
	query := `
		SELECT
			tool_name,
			namespace,
			COUNT(*) as invocations,
			COUNT(DISTINCT user_id) as unique_users,
			AVG(latency_ms) as avg_latency_ms,
			SUM(CASE WHEN error_message != '' THEN 1.0 ELSE 0.0 END) / COUNT(*) as error_rate
		FROM events
		WHERE timestamp > current_timestamp::TIMESTAMP - INTERVAL '` + formatInterval(period) + `'
		  AND tool_name IS NOT NULL AND tool_name != ''
		GROUP BY tool_name, namespace
		ORDER BY invocations DESC
		LIMIT ?
	`

	rows, err := s.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []ToolPopularity
	for rows.Next() {
		var tp ToolPopularity
		if err := rows.Scan(&tp.ToolName, &tp.Namespace, &tp.Invocations, &tp.UniqueUsers, &tp.AvgLatencyMs, &tp.ErrorRate); err != nil {
			return nil, err
		}
		results = append(results, tp)
	}

	return results, rows.Err()
}

// GetRequestTimeSeries returns request counts over time
func (s *Service) GetRequestTimeSeries(ctx context.Context, period time.Duration, bucketSize time.Duration) ([]TimeSeriesPoint, error) {
	bucketStr := formatInterval(bucketSize)
	periodStr := formatInterval(period)

	query := `
		SELECT
			time_bucket(INTERVAL '` + bucketStr + `', timestamp) as bucket,
			COUNT(*) as count
		FROM events
		WHERE timestamp > current_timestamp::TIMESTAMP - INTERVAL '` + periodStr + `'
		GROUP BY bucket
		ORDER BY bucket ASC
	`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []TimeSeriesPoint
	for rows.Next() {
		var point TimeSeriesPoint
		if err := rows.Scan(&point.Timestamp, &point.Value); err != nil {
			return nil, err
		}
		results = append(results, point)
	}

	return results, rows.Err()
}

// GetUserStats returns detailed stats for a specific user
func (s *Service) GetUserStats(ctx context.Context, userID string, period time.Duration) (*UsageStats, error) {
	query := `
		SELECT
			user_id,
			'' as namespace,
			COUNT(*) as request_count,
			SUM(CASE WHEN error_message != '' THEN 1 ELSE 0 END) as error_count,
			AVG(latency_ms) as avg_latency_ms,
			SUM(request_size) as total_req_bytes,
			SUM(response_size) as total_resp_bytes
		FROM events
		WHERE user_id = ?
		  AND timestamp > current_timestamp::TIMESTAMP - INTERVAL '` + formatInterval(period) + `'
		GROUP BY user_id
	`

	var stat UsageStats
	err := s.db.QueryRowContext(ctx, query, userID).Scan(
		&stat.UserID, &stat.Namespace, &stat.RequestCount, &stat.ErrorCount,
		&stat.AvgLatencyMs, &stat.TotalReqBytes, &stat.TotalRespBytes,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &stat, nil
}

// formatInterval converts a Go duration to DuckDB interval format
func formatInterval(d time.Duration) string {
	hours := int(d.Hours())
	if hours >= 24 {
		days := hours / 24
		return fmt.Sprintf("%d days", days)
	}
	if hours > 0 {
		return fmt.Sprintf("%d hours", hours)
	}
	minutes := int(d.Minutes())
	return fmt.Sprintf("%d minutes", minutes)
}
