package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sekoudoumbouya/mcp-gateway/internal/analytics"
)

// AnalyticsAPI provides REST endpoints for analytics data
type AnalyticsAPI struct {
	service *analytics.Service
}

// NewAnalyticsAPI creates a new analytics API handler
func NewAnalyticsAPI(service *analytics.Service) *AnalyticsAPI {
	return &AnalyticsAPI{service: service}
}

// RegisterRoutes registers analytics routes on a router group
func (a *AnalyticsAPI) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/usage", a.GetUsage)
	rg.GET("/usage/:user_id", a.GetUserUsage)
	rg.GET("/tools", a.GetToolPopularity)
	rg.GET("/timeseries", a.GetTimeSeries)
}

// GetUsage returns usage statistics
func (a *AnalyticsAPI) GetUsage(c *gin.Context) {
	period := parsePeriod(c.DefaultQuery("period", "7d"))
	groupBy := c.DefaultQuery("group_by", "user")

	var results any
	var err error

	switch groupBy {
	case "tool":
		results, err = a.service.GetUsageByTool(c.Request.Context(), period)
	default:
		results, err = a.service.GetUsageByUser(c.Request.Context(), period)
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"period":  period.String(),
		"results": results,
	})
}

// GetUserUsage returns usage for a specific user
func (a *AnalyticsAPI) GetUserUsage(c *gin.Context) {
	userID := c.Param("user_id")
	period := parsePeriod(c.DefaultQuery("period", "7d"))

	stats, err := a.service.GetUserStats(c.Request.Context(), userID, period)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	if stats == nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "user not found or no usage data",
		})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// GetToolPopularity returns tool popularity ranking
func (a *AnalyticsAPI) GetToolPopularity(c *gin.Context) {
	period := parsePeriod(c.DefaultQuery("period", "7d"))
	limit := parseLimit(c.DefaultQuery("limit", "20"))

	results, err := a.service.GetToolPopularity(c.Request.Context(), period, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"period":  period.String(),
		"tools":   results,
	})
}

// GetTimeSeries returns time series data
func (a *AnalyticsAPI) GetTimeSeries(c *gin.Context) {
	period := parsePeriod(c.DefaultQuery("period", "24h"))
	bucket := parsePeriod(c.DefaultQuery("bucket", "1h"))

	results, err := a.service.GetRequestTimeSeries(c.Request.Context(), period, bucket)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"period":  period.String(),
		"bucket":  bucket.String(),
		"data":    results,
	})
}

// parsePeriod parses a period string like "7d", "24h", "1h"
func parsePeriod(s string) time.Duration {
	if len(s) < 2 {
		return 7 * 24 * time.Hour
	}

	num, err := strconv.Atoi(s[:len(s)-1])
	if err != nil {
		return 7 * 24 * time.Hour
	}

	unit := s[len(s)-1]
	switch unit {
	case 'd':
		return time.Duration(num) * 24 * time.Hour
	case 'h':
		return time.Duration(num) * time.Hour
	case 'm':
		return time.Duration(num) * time.Minute
	default:
		return 7 * 24 * time.Hour
	}
}

func parseLimit(s string) int {
	limit, err := strconv.Atoi(s)
	if err != nil || limit < 1 {
		return 20
	}
	if limit > 1000 {
		return 1000
	}
	return limit
}
