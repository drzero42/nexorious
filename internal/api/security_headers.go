package api

import "github.com/labstack/echo/v5"

// contentSecurityPolicy lets scripts come from the server only, so the app and
// the standalone pages keep no inline script or inline event handler
// (ui.TestPages_NoInlineScript). Styles may be inline: the editor and
// the UI components set them. Images come from the server and from IGDB's
// image host, which serves cover art until it is downloaded; blob: is for the
// preview of an image chosen as a Custom cover. frame-ancestors forbids framing
// by any site, as X-Frame-Options does for older browsers.
const contentSecurityPolicy = "script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' blob: https://images.igdb.com; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"frame-ancestors 'none'"

// securityHeaders sets the security headers on every response. There is no
// setting: a reverse proxy can replace them, e.g. to let a dashboard frame the
// app.
func securityHeaders() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			h := c.Response().Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "same-origin")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Content-Security-Policy", contentSecurityPolicy)
			return next(c)
		}
	}
}
