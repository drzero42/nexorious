package middleware

import (
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/labstack/echo/v5"
)

var maintenanceMode atomic.Bool

func SetMaintenanceMode(enabled bool) {
	maintenanceMode.Store(enabled)
}

func IsMaintenanceMode() bool {
	return maintenanceMode.Load()
}

func MaintenanceMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if !IsMaintenanceMode() {
				return next(c)
			}
			path := c.Request().URL.Path
			if path == "/health" ||
				path == "/metrics" ||
				strings.HasPrefix(path, "/api/admin/backups") ||
				path == "/api/auth/me" ||
				path == "/static/app.css" ||
				path == "/logo.svg" ||
				path == "/favicon.svg" ||
				path == "/favicon.ico" ||
				path == "/apple-touch-icon.png" ||
				path == "/manifest.webmanifest" ||
				path == "/icon-192.png" ||
				path == "/icon-512.png" ||
				path == "/icon-maskable-512.png" {
				return next(c)
			}
			return c.JSON(http.StatusServiceUnavailable, map[string]any{
				"error":            "Service Unavailable",
				"detail":           "Restore in progress",
				"maintenance_mode": true,
			})
		}
	}
}
