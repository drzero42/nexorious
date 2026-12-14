package config

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Config holds all application configuration parsed from environment variables.
type Config struct {
	// -------------------------------------------------------------------------
	// Database
	// -------------------------------------------------------------------------

	// DatabaseURL takes priority when non-empty. When absent, the URL is
	// constructed from the individual DB_* vars below.
	DatabaseURL string `env:"DATABASE_URL"`

	// Individual DB connection vars — fallback when DATABASE_URL is not set.
	// Defaults match the dev URL: postgresql://nexorious:nexorious@localhost:5432/nexorious
	DbHost     string `env:"DB_HOST"     envDefault:"localhost"`
	DbPort     int    `env:"DB_PORT"     envDefault:"5432"`
	DbUser     string `env:"DB_USER"     envDefault:"nexorious"`
	DbPassword string `env:"DB_PASSWORD" envDefault:"nexorious"`
	DbName     string `env:"DB_NAME"     envDefault:"nexorious"`

	// -------------------------------------------------------------------------
	// Security
	// -------------------------------------------------------------------------

	// DBEncryptionKey is used for at-rest encryption of storefront credentials.
	// Generate with: openssl rand -base64 32
	DBEncryptionKey string `env:"DB_ENCRYPTION_KEY,required"`

	// SessionExpireDays controls Max-Age of the session cookie and the
	// expires_at stored in user_sessions. Default 30 days.
	SessionExpireDays int `env:"SESSION_EXPIRE_DAYS" envDefault:"30"`

	// SessionCookieSecure controls the Secure flag on the session cookie.
	// Set to false when running behind plain HTTP (e.g. local LAN testing).
	// Default true; should remain true in production (HTTPS only).
	SessionCookieSecure bool `env:"SESSION_COOKIE_SECURE" envDefault:"true"`

	// -------------------------------------------------------------------------
	// IGDB
	// -------------------------------------------------------------------------

	IGDBClientID          string  `env:"IGDB_CLIENT_ID"`
	IGDBClientSecret      string  `env:"IGDB_CLIENT_SECRET"`
	IGDBAccessToken       string  `env:"IGDB_ACCESS_TOKEN"`
	IGDBRequestsPerSecond float64 `env:"IGDB_REQUESTS_PER_SECOND" envDefault:"4.0"`
	IGDBBurstCapacity     int     `env:"IGDB_BURST_CAPACITY"      envDefault:"4"`
	IGDBMaxRetries        int     `env:"IGDB_MAX_RETRIES"         envDefault:"3"`
	IGDBBackoffFactor     float64 `env:"IGDB_BACKOFF_FACTOR"      envDefault:"1.0"`

	// -------------------------------------------------------------------------
	// Steam
	// -------------------------------------------------------------------------

	SteamRequestsPerSecond float64 `env:"STEAM_REQUESTS_PER_SECOND" envDefault:"5.0"`
	SteamBurstCapacity     int     `env:"STEAM_BURST_CAPACITY"      envDefault:"1"`

	// -------------------------------------------------------------------------
	// Storage
	// -------------------------------------------------------------------------

	StoragePath string `env:"STORAGE_PATH" envDefault:"./storage"`
	BackupPath  string `env:"BACKUP_PATH"  envDefault:"./storage/backups"`

	// SkipPreMigrationBackup is SKIP_PRE_MIGRATION_BACKUP as set; read it
	// through PreMigrationBackupSkipped.
	SkipPreMigrationBackup string `env:"SKIP_PRE_MIGRATION_BACKUP"`

	// -------------------------------------------------------------------------
	// Application
	// -------------------------------------------------------------------------

	Port     int    `env:"PORT"      envDefault:"8000"`
	LogLevel string `env:"LOG_LEVEL" envDefault:"info"`
	Debug    bool   `env:"DEBUG"`

	// UpdateCheckEnabled controls the periodic GitHub release check that powers
	// the "newer version available" sidebar notice and admin notification.
	// Set false to disable the check entirely (no outbound GitHub requests).
	UpdateCheckEnabled bool `env:"UPDATE_CHECK_ENABLED" envDefault:"true"`

	// MCPEnabled serves the MCP tools at POST /api/mcp (Bearer API key only).
	// When false the route is not registered.
	MCPEnabled bool `env:"MCP_ENABLED" envDefault:"true"`

	// CORSOrigins is only needed in development; production is same-origin.
	// /api/mcp also trusts these origins in its cross-origin check.
	CORSOrigins []string `env:"CORS_ORIGINS" envSeparator:","`

	// TrustedProxies lists the reverse proxies whose X-Forwarded-For the
	// server believes, as addresses or CIDR ranges. A request from any other
	// peer has the connection's address as its client address. An invalid
	// entry fails the config load.
	TrustedProxies []ProxyRange `env:"TRUSTED_PROXIES" envSeparator:","`

	// -------------------------------------------------------------------------
	// Workers
	// -------------------------------------------------------------------------

	WorkerCount int `env:"WORKER_COUNT" envDefault:"4"`

	// -------------------------------------------------------------------------
	// Scheduler
	// -------------------------------------------------------------------------

	// MetadataRefreshInterval is a Go duration string (e.g. "24h").
	// The backup schedule is stored in the backup_config table, not here.
	MetadataRefreshInterval string `env:"METADATA_REFRESH_INTERVAL" envDefault:"24h"`

	// MetadataRefreshWorkers is the concurrency of the dedicated metadata_refresh
	// River queue. Default 1 keeps the nightly refresh to ~half the IGDB rate
	// budget so user-facing IGDB traffic stays responsive; raise it to finish
	// faster at the cost of crowding user IGDB requests.
	MetadataRefreshWorkers int `env:"METADATA_REFRESH_WORKERS" envDefault:"1"`

	// MetadataRefreshMinAge is a Go duration string; a game is only re-refreshed
	// once its last_updated is older than this. Set slightly below
	// METADATA_REFRESH_INTERVAL (default 23h vs 24h) so a game refreshed
	// yesterday is reliably eligible today despite scheduler jitter.
	MetadataRefreshMinAge string `env:"METADATA_REFRESH_MIN_AGE" envDefault:"23h"`

	// SyncHistoryRetentionDays is the number of days a Job's Diff rows are kept.
	// Rows older than this are deleted by the nightly cleanup worker (CleanupDiffWorker).
	SyncHistoryRetentionDays int `env:"SYNC_HISTORY_RETENTION_DAYS" envDefault:"90"`

	NotifyEventsRetentionDays int `env:"NOTIFY_EVENTS_RETENTION_DAYS" envDefault:"90"`

	// NotifyBlockedDestinations names the addresses a notification channel may
	// not send to: "local" (loopback and link-local), "private" (those and the
	// private ranges) or "none". serve parses it (notify.ParseDestinationPolicy)
	// and refuses to start on any other value.
	NotifyBlockedDestinations string `env:"NOTIFY_BLOCKED_DESTINATIONS" envDefault:"local"`

	// -------------------------------------------------------------------------
	// Rate limiter
	// -------------------------------------------------------------------------

	// RateLimiterBackend selects the rate limiter implementation: "local" or "postgres".
	RateLimiterBackend string `env:"RATE_LIMITER_BACKEND" envDefault:"local"`

	// -------------------------------------------------------------------------
	// Epic / Legendary
	// -------------------------------------------------------------------------

	// LegendaryWorkDir is the base directory for per-user Legendary config dirs.
	// When empty, Epic sync is disabled.
	LegendaryWorkDir string `env:"LEGENDARY_WORK_DIR"`

	// -------------------------------------------------------------------------
	// Observability
	// -------------------------------------------------------------------------

	// OTELServiceName is the service.name resource attribute attached to all
	// metrics (and, once #911 lands, traces).
	OTELServiceName string `env:"OTEL_SERVICE_NAME" envDefault:"nexorious"`

	// OTELMetricsEnabled controls whether the OTel meter provider and the
	// always-on Prometheus /metrics endpoint are wired up. Default true.
	OTELMetricsEnabled bool `env:"OTEL_METRICS_ENABLED" envDefault:"true"`

	// PprofEnabled gates a loopback-only net/http/pprof listener for on-demand
	// heap/goroutine/CPU profiling. Default off; never exposed publicly.
	PprofEnabled bool `env:"PPROF_ENABLED" envDefault:"false"`

	// PprofAddr is the bind address for the pprof listener when enabled. Keep it
	// on loopback (127.0.0.1); reach it via `kubectl port-forward` + go tool pprof.
	PprofAddr string `env:"PPROF_ADDR" envDefault:"127.0.0.1:6060"`

	// OTELExporterOTLPEndpoint gates trace export: when set (e.g.
	// "http://collector:4318"), an OTLP/HTTP trace exporter is initialized and
	// the drop-in span sources (otelriver, bunotel, otelhttp) start exporting.
	// Unset = tracing fully off (no-op tracer, zero overhead). The exporter and
	// SDK also honor the other standard OTel env vars natively
	// (OTEL_TRACES_SAMPLER, OTEL_TRACES_SAMPLER_ARG, OTEL_BSP_*,
	// OTEL_EXPORTER_OTLP_HEADERS, ...).
	OTELExporterOTLPEndpoint string `env:"OTEL_EXPORTER_OTLP_ENDPOINT"`
}

// Load parses Config from environment variables and assembles DatabaseURL
// when DATABASE_URL is not set explicitly.
func Load() (*Config, error) {
	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	cfg.resolveDatabaseURL()
	return cfg, nil
}

// ProxyRange is one TRUSTED_PROXIES entry: a CIDR range, or a bare address
// for that one host.
type ProxyRange struct{ net.IPNet }

// UnmarshalText parses an address or a CIDR range.
func (r *ProxyRange) UnmarshalText(text []byte) error {
	s := strings.TrimSpace(string(text))
	if ip := net.ParseIP(s); ip != nil {
		bits := 8 * net.IPv6len
		if v4 := ip.To4(); v4 != nil {
			ip, bits = v4, 8*net.IPv4len
		}
		r.IPNet = net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}
		return nil
	}
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		return fmt.Errorf("trusted proxy %q: want an IP address or a CIDR range", s)
	}
	r.IPNet = *n
	return nil
}

// PreMigrationBackupSkipped reports whether a migration run skips its
// pre-migration backup: only when SKIP_PRE_MIGRATION_BACKUP is exactly "true".
// Any other value takes the backup, so a typo never skips it.
func (c *Config) PreMigrationBackupSkipped() bool {
	return c.SkipPreMigrationBackup == "true"
}

// MetadataRefreshMinAgeDuration parses MetadataRefreshMinAge, falling back to
// 23h on an empty/invalid value or a non-positive duration.
func (c *Config) MetadataRefreshMinAgeDuration() time.Duration {
	d, err := time.ParseDuration(c.MetadataRefreshMinAge)
	if err != nil || d <= 0 {
		return 23 * time.Hour
	}
	return d
}

// resolveDatabaseURL builds DatabaseURL from individual DB_* vars when
// DATABASE_URL is not set. Special characters in user/password are
// percent-encoded using url.UserPassword, which correctly encodes userinfo
// authority components (e.g. spaces as %20, @ as %40).
func (c *Config) resolveDatabaseURL() {
	if c.DatabaseURL != "" {
		return
	}
	u := &url.URL{
		Scheme: "postgresql",
		User:   url.UserPassword(c.DbUser, c.DbPassword),
		Host:   fmt.Sprintf("%s:%d", c.DbHost, c.DbPort),
		Path:   "/" + c.DbName,
	}
	c.DatabaseURL = u.String()
}
