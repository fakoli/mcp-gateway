package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sekoudoumbouya/mcp-gateway/internal/db"
)

// Handler handles MCP requests via Streamable HTTP transport
type Handler struct {
	router      *Router
	eventLogger *db.EventLogger
	httpClient  *http.Client
}

// NewHandler creates a new MCP gateway handler
func NewHandler(router *Router, eventLogger *db.EventLogger) *Handler {
	return &Handler{
		router:      router,
		eventLogger: eventLogger,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute, // Long timeout for streaming
		},
	}
}

// MCPRequest represents a JSON-RPC 2.0 request
type MCPRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// MCPResponse represents a JSON-RPC 2.0 response
type MCPResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *MCPError       `json:"error,omitempty"`
}

// MCPError represents a JSON-RPC 2.0 error
type MCPError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// HandleMCP is the main handler for MCP requests
func (h *Handler) HandleMCP(c *gin.Context) {
	namespace := c.Param("namespace")

	// Resolve namespace
	ns, err := h.router.Resolve(namespace)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"jsonrpc": "2.0",
			"error": MCPError{
				Code:    -32600,
				Message: fmt.Sprintf("Unknown namespace: %s", namespace),
			},
		})
		return
	}

	// Read request body
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"jsonrpc": "2.0",
			"error": MCPError{
				Code:    -32700,
				Message: "Failed to read request body",
			},
		})
		return
	}

	// Parse the request to extract method/tool info for logging
	var mcpReq MCPRequest
	if err := json.Unmarshal(body, &mcpReq); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"jsonrpc": "2.0",
			"error": MCPError{
				Code:    -32700,
				Message: "Parse error: invalid JSON",
			},
		})
		return
	}

	// Extract tool name if this is a tools/call request
	toolName := ""
	if mcpReq.Method == "tools/call" {
		var params struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(mcpReq.Params, &params); err == nil {
			toolName = params.Name
		}
	}

	// Get user from context (set by auth middleware)
	userID := c.GetString("user_id")
	if userID == "" {
		userID = "anonymous"
	}

	// Check if tool is allowed
	if toolName != "" && !h.router.IsToolAllowed(namespace, toolName) {
		h.logEvent(c.Request.Context(), userID, namespace, mcpReq.Method, toolName, len(body), 0, time.Duration(0), http.StatusForbidden, "tool not allowed")
		c.JSON(http.StatusForbidden, gin.H{
			"jsonrpc": "2.0",
			"id":      mcpReq.ID,
			"error": MCPError{
				Code:    -32600,
				Message: fmt.Sprintf("Tool not allowed: %s", toolName),
			},
		})
		return
	}

	startTime := time.Now()

	// Check content type to determine response mode
	acceptHeader := c.GetHeader("Accept")
	isSSE := strings.Contains(acceptHeader, "text/event-stream")

	if isSSE {
		h.handleSSE(c, ns, body, mcpReq, userID, startTime)
	} else {
		h.handleHTTP(c, ns, body, mcpReq, userID, startTime)
	}
}

// handleHTTP handles standard HTTP request/response
func (h *Handler) handleHTTP(c *gin.Context, ns *Namespace, body []byte, mcpReq MCPRequest, userID string, startTime time.Time) {
	// Forward request to target MCP server
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, ns.URL.String(), bytes.NewReader(body))
	if err != nil {
		h.sendError(c, mcpReq.ID, -32603, "Failed to create request")
		return
	}

	// Copy headers
	req.Header.Set("Content-Type", "application/json")
	if auth := c.GetHeader("Authorization"); auth != "" {
		req.Header.Set("Authorization", auth)
	}

	resp, err := h.httpClient.Do(req)
	if err != nil {
		h.logEvent(c.Request.Context(), userID, ns.Name, mcpReq.Method, h.extractToolName(mcpReq), len(body), 0, time.Since(startTime), http.StatusBadGateway, err.Error())
		h.sendError(c, mcpReq.ID, -32603, fmt.Sprintf("Failed to connect to MCP server: %v", err))
		return
	}
	defer resp.Body.Close()

	// Read response
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		h.logEvent(c.Request.Context(), userID, ns.Name, mcpReq.Method, h.extractToolName(mcpReq), len(body), 0, time.Since(startTime), http.StatusBadGateway, err.Error())
		h.sendError(c, mcpReq.ID, -32603, "Failed to read response from MCP server")
		return
	}

	// Log the event
	h.logEvent(c.Request.Context(), userID, ns.Name, mcpReq.Method, h.extractToolName(mcpReq), len(body), len(respBody), time.Since(startTime), resp.StatusCode, "")

	// Copy response headers
	for k, v := range resp.Header {
		if len(v) > 0 {
			c.Header(k, v[0])
		}
	}

	c.Data(resp.StatusCode, "application/json", respBody)
}

// handleSSE handles Server-Sent Events streaming
func (h *Handler) handleSSE(c *gin.Context, ns *Namespace, body []byte, mcpReq MCPRequest, userID string, startTime time.Time) {
	// Forward request to target MCP server with SSE
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, ns.URL.String(), bytes.NewReader(body))
	if err != nil {
		h.sendError(c, mcpReq.ID, -32603, "Failed to create request")
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if auth := c.GetHeader("Authorization"); auth != "" {
		req.Header.Set("Authorization", auth)
	}

	resp, err := h.httpClient.Do(req)
	if err != nil {
		h.logEvent(c.Request.Context(), userID, ns.Name, mcpReq.Method, h.extractToolName(mcpReq), len(body), 0, time.Since(startTime), http.StatusBadGateway, err.Error())
		h.sendError(c, mcpReq.ID, -32603, fmt.Sprintf("Failed to connect to MCP server: %v", err))
		return
	}
	defer resp.Body.Close()

	// Set SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(resp.StatusCode)

	// Stream response
	totalBytes := 0
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024) // Allow larger lines

	for scanner.Scan() {
		line := scanner.Text()
		totalBytes += len(line)
		c.Writer.WriteString(line + "\n")
		c.Writer.Flush()
	}

	if err := scanner.Err(); err != nil {
		h.logEvent(c.Request.Context(), userID, ns.Name, mcpReq.Method, h.extractToolName(mcpReq), len(body), totalBytes, time.Since(startTime), resp.StatusCode, err.Error())
		return
	}

	h.logEvent(c.Request.Context(), userID, ns.Name, mcpReq.Method, h.extractToolName(mcpReq), len(body), totalBytes, time.Since(startTime), resp.StatusCode, "")
}

func (h *Handler) extractToolName(req MCPRequest) string {
	if req.Method == "tools/call" {
		var params struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(req.Params, &params); err == nil {
			return params.Name
		}
	}
	return ""
}

func (h *Handler) logEvent(ctx context.Context, userID, namespace, method, toolName string, reqSize, respSize int, latency time.Duration, statusCode int, errMsg string) {
	if h.eventLogger == nil {
		return
	}

	h.eventLogger.LogRequest(ctx, db.RequestLog{
		UserID:       userID,
		Namespace:    namespace,
		Method:       method,
		ToolName:     toolName,
		RequestSize:  reqSize,
		ResponseSize: respSize,
		Latency:      latency,
		StatusCode:   statusCode,
		Error:        errMsg,
	})
}

func (h *Handler) sendError(c *gin.Context, id interface{}, code int, message string) {
	c.JSON(http.StatusOK, gin.H{
		"jsonrpc": "2.0",
		"id":      id,
		"error": MCPError{
			Code:    code,
			Message: message,
		},
	})
}

// ListNamespaces returns all available namespaces
func (h *Handler) ListNamespaces(c *gin.Context) {
	namespaces := h.router.List()

	result := make([]gin.H, 0, len(namespaces))
	for _, ns := range namespaces {
		result = append(result, gin.H{
			"name":        ns.Name,
			"description": ns.Description,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"namespaces": result,
	})
}

// HealthCheck returns gateway health status
func (h *Handler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "healthy",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}
