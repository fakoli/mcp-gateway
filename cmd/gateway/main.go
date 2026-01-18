package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
	"github.com/sekoudoumbouya/mcp-gateway/internal/analytics"
	"github.com/sekoudoumbouya/mcp-gateway/internal/api"
	"github.com/sekoudoumbouya/mcp-gateway/internal/auth"
	"github.com/sekoudoumbouya/mcp-gateway/internal/config"
	"github.com/sekoudoumbouya/mcp-gateway/internal/db"
	"github.com/sekoudoumbouya/mcp-gateway/internal/gateway"
)

func main() {
	configPath := flag.String("config", "config.yaml", "Path to configuration file")
	flag.Parse()

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	log.Printf("Starting MCP Gateway on %s", cfg.Address())
	log.Printf("Database: %s", cfg.Database.Path)
	log.Printf("Namespaces: %d configured", len(cfg.Namespaces))

	// Initialize DuckDB
	database, err := db.Open(cfg.Database.Path)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer database.Close()
	log.Println("Database initialized")

	// Create event logger
	eventLogger := db.NewEventLogger(database)

	// Create router
	router, err := gateway.NewRouter(cfg)
	if err != nil {
		log.Fatalf("Failed to create router: %v", err)
	}

	// Create handler
	handler := gateway.NewHandler(router, eventLogger)

	// Create auth middleware
	authMiddleware := auth.NewMiddleware(cfg)

	// Create analytics service and API
	analyticsService := analytics.NewService(database.DB)
	analyticsAPI := api.NewAnalyticsAPI(analyticsService)

	// Setup Gin
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(gin.Logger())

	// Health check
	r.GET("/health", handler.HealthCheck)

	// List namespaces
	r.GET("/namespaces", handler.ListNamespaces)

	// MCP endpoints with auth
	mcp := r.Group("/mcp")
	mcp.Use(authMiddleware.Authenticate())
	{
		// Standard MCP endpoint: POST /mcp/:namespace
		mcp.POST("/:namespace", handler.HandleMCP)
	}

	// Analytics endpoints (protected)
	analyticsGroup := r.Group("/analytics")
	analyticsGroup.Use(authMiddleware.Authenticate())
	analyticsAPI.RegisterRoutes(analyticsGroup)

	// Start server
	go func() {
		if err := r.Run(cfg.Address()); err != nil {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down MCP Gateway...")
}
