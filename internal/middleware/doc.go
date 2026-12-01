// Package middleware holds the process-wide maintenance mode. A backup restore
// switches it on (SetMaintenanceMode) and nothing switches it off: the restore
// ends by restarting the process. While it is on, MaintenanceMiddleware answers
// every request with 503 except health, metrics, the backup admin API,
// /api/auth/me and the static brand assets, so the UI can show the restore.
package middleware
