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

// brandAssets are the SPA's icons and web app manifest. The standalone
// migrate and setup pages link them, and browsers fetch them on their own (an
// installed app's icon, the manifest), so they load past every gate but the
// database-error one: migrate, setup and maintenance.
var brandAssets = map[string]bool{
	"/logo.svg":              true,
	"/favicon.svg":           true,
	"/favicon.ico":           true,
	"/apple-touch-icon.png":  true,
	"/manifest.webmanifest":  true,
	"/icon-192.png":          true,
	"/icon-512.png":          true,
	"/icon-maskable-512.png": true,
}

// IsBrandAsset reports whether path is one of the brand assets.
func IsBrandAsset(path string) bool { return brandAssets[path] }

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
				IsBrandAsset(path) {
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
