package gateway

import (
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/sekoudoumbouya/mcp-gateway/internal/config"
)

// Router handles namespace-based routing to MCP servers
type Router struct {
	namespaces map[string]*Namespace
	mu         sync.RWMutex
}

// Namespace represents a registered MCP server
type Namespace struct {
	Name        string
	URL         *url.URL
	Description string
	AllowedTools []string
}

// NewRouter creates a router from configuration
func NewRouter(cfg *config.Config) (*Router, error) {
	r := &Router{
		namespaces: make(map[string]*Namespace),
	}

	for name, nsCfg := range cfg.Namespaces {
		parsedURL, err := url.Parse(nsCfg.URL)
		if err != nil {
			return nil, fmt.Errorf("parsing URL for namespace %q: %w", name, err)
		}

		r.namespaces[name] = &Namespace{
			Name:        name,
			URL:         parsedURL,
			Description: nsCfg.Description,
			AllowedTools: nsCfg.AllowedTools,
		}
	}

	return r, nil
}

// Resolve looks up a namespace and returns the target MCP server
func (r *Router) Resolve(namespace string) (*Namespace, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ns, ok := r.namespaces[namespace]
	if !ok {
		return nil, fmt.Errorf("namespace not found: %s", namespace)
	}

	return ns, nil
}

// List returns all registered namespaces
func (r *Router) List() []*Namespace {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*Namespace, 0, len(r.namespaces))
	for _, ns := range r.namespaces {
		result = append(result, ns)
	}
	return result
}

// BuildTargetURL constructs the full URL for the target MCP server
func (r *Router) BuildTargetURL(namespace string, path string) (string, error) {
	ns, err := r.Resolve(namespace)
	if err != nil {
		return "", err
	}

	// Combine the namespace URL with the request path
	targetURL := *ns.URL
	targetURL.Path = strings.TrimSuffix(targetURL.Path, "/") + "/" + strings.TrimPrefix(path, "/")

	return targetURL.String(), nil
}

// IsToolAllowed checks if a tool is allowed for a namespace
func (r *Router) IsToolAllowed(namespace, toolName string) bool {
	ns, err := r.Resolve(namespace)
	if err != nil {
		return false
	}

	// If no tools are specified, all are allowed
	if len(ns.AllowedTools) == 0 {
		return true
	}

	for _, allowed := range ns.AllowedTools {
		if allowed == toolName || allowed == "*" {
			return true
		}
	}

	return false
}
