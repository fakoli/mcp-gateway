package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/sekoudoumbouya/mcp-gateway/internal/config"
)

// Middleware provides API key authentication
type Middleware struct {
	config *config.Config
}

// NewMiddleware creates a new auth middleware
func NewMiddleware(cfg *config.Config) *Middleware {
	return &Middleware{config: cfg}
}

// Authenticate validates API key and sets user context
func (m *Middleware) Authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !m.config.Auth.Enabled {
			c.Set("user_id", "anonymous")
			c.Next()
			return
		}

		// Extract API key from Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"jsonrpc": "2.0",
				"error": gin.H{
					"code":    -32600,
					"message": "Missing Authorization header",
				},
			})
			return
		}

		// Support both "Bearer <key>" and plain "<key>"
		apiKey := authHeader
		if strings.HasPrefix(authHeader, "Bearer ") {
			apiKey = strings.TrimPrefix(authHeader, "Bearer ")
		}

		// Validate API key
		keyConfig, ok := m.config.Auth.APIKeys[apiKey]
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"jsonrpc": "2.0",
				"error": gin.H{
					"code":    -32600,
					"message": "Invalid API key",
				},
			})
			return
		}

		// Check namespace access
		namespace := c.Param("namespace")
		if namespace != "" && len(keyConfig.Namespaces) > 0 {
			allowed := false
			for _, ns := range keyConfig.Namespaces {
				if ns == namespace || ns == "*" {
					allowed = true
					break
				}
			}
			if !allowed {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"jsonrpc": "2.0",
					"error": gin.H{
						"code":    -32600,
						"message": "Access denied to namespace",
					},
				})
				return
			}
		}

		// Set user context
		c.Set("user_id", keyConfig.UserID)
		c.Set("api_key", apiKey)

		c.Next()
	}
}

// RequireNamespace ensures the user has access to the specified namespace
func (m *Middleware) RequireNamespace(namespace string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !m.config.Auth.Enabled {
			c.Next()
			return
		}

		apiKey := c.GetString("api_key")
		if apiKey == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"jsonrpc": "2.0",
				"error": gin.H{
					"code":    -32600,
					"message": "Not authenticated",
				},
			})
			return
		}

		keyConfig, ok := m.config.Auth.APIKeys[apiKey]
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"jsonrpc": "2.0",
				"error": gin.H{
					"code":    -32600,
					"message": "Invalid API key",
				},
			})
			return
		}

		if len(keyConfig.Namespaces) > 0 {
			allowed := false
			for _, ns := range keyConfig.Namespaces {
				if ns == namespace || ns == "*" {
					allowed = true
					break
				}
			}
			if !allowed {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"jsonrpc": "2.0",
					"error": gin.H{
						"code":    -32600,
						"message": "Access denied to namespace",
					},
				})
				return
			}
		}

		c.Next()
	}
}
