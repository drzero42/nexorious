package config_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/notify"
)

func TestLoad_DatabaseURLFromIndividualVars(t *testing.T) {
	// Clear DATABASE_URL so the fallback path is exercised.
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DB_HOST", "db.example.com")
	t.Setenv("DB_PORT", "5433")
	t.Setenv("DB_USER", "myuser")
	t.Setenv("DB_PASSWORD", "p@ss word!")
	t.Setenv("DB_NAME", "mydb")
	// Required fields.
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")
	t.Setenv("IGDB_CLIENT_ID", "testclientid")
	t.Setenv("IGDB_CLIENT_SECRET", "testclientsecret")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	// Password and user must be percent-encoded; special chars in password.
	want := "postgresql://myuser:p%40ss%20word%21@db.example.com:5433/mydb"
	if cfg.DatabaseURL != want {
		t.Errorf("DatabaseURL = %q; want %q", cfg.DatabaseURL, want)
	}
}

func TestLoad_DatabaseURLExplicit(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgresql://override:pass@host/db")
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")
	t.Setenv("IGDB_CLIENT_ID", "testclientid")
	t.Setenv("IGDB_CLIENT_SECRET", "testclientsecret")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	const wantURL = "postgresql://override:pass@host/db"
	if cfg.DatabaseURL != wantURL {
		t.Errorf("DatabaseURL = %q; want %q", cfg.DatabaseURL, wantURL)
	}
}

func TestLoad_RequiredFieldsMissing(t *testing.T) {
	// DB_ENCRYPTION_KEY is required.
	saved := os.Getenv("DB_ENCRYPTION_KEY")
	os.Unsetenv("DB_ENCRYPTION_KEY") //nolint:errcheck
	t.Cleanup(func() {
		if saved != "" {
			os.Setenv("DB_ENCRYPTION_KEY", saved) //nolint:errcheck
		} else {
			os.Unsetenv("DB_ENCRYPTION_KEY") //nolint:errcheck
		}
	})

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error when DB_ENCRYPTION_KEY is missing, got nil")
	}
}

func TestLoad_SucceedsWithoutIGDBVars(t *testing.T) {
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")
	// Explicitly unset IGDB vars to ensure they're not inherited.
	os.Unsetenv("IGDB_CLIENT_ID")     //nolint:errcheck
	os.Unsetenv("IGDB_CLIENT_SECRET") //nolint:errcheck

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() should succeed without IGDB vars, got error: %v", err)
	}
	if cfg.IGDBClientID != "" {
		t.Errorf("IGDBClientID = %q; want empty string", cfg.IGDBClientID)
	}
	if cfg.IGDBClientSecret != "" {
		t.Errorf("IGDBClientSecret = %q; want empty string", cfg.IGDBClientSecret)
	}
}

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")
	t.Setenv("IGDB_CLIENT_ID", "testclientid")
	t.Setenv("IGDB_CLIENT_SECRET", "testclientsecret")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Port != 8000 {
		t.Errorf("Port = %d; want 8000", cfg.Port)
	}
	if cfg.WorkerCount != 4 {
		t.Errorf("WorkerCount = %d; want 4", cfg.WorkerCount)
	}
	if cfg.SessionExpireDays != 30 {
		t.Errorf("SessionExpireDays = %d; want 30", cfg.SessionExpireDays)
	}
	if cfg.RateLimiterBackend != "local" {
		t.Errorf("RateLimiterBackend = %q; want local", cfg.RateLimiterBackend)
	}
}

func TestLoad_ObservabilityDefaults(t *testing.T) {
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")
	t.Setenv("IGDB_CLIENT_ID", "testclientid")
	t.Setenv("IGDB_CLIENT_SECRET", "testclientsecret")
	// Isolate from ambient OTel/pprof env; empty values fall back to envDefault.
	t.Setenv("OTEL_SERVICE_NAME", "")
	t.Setenv("OTEL_METRICS_ENABLED", "")
	t.Setenv("PPROF_ENABLED", "")
	t.Setenv("PPROF_ADDR", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.OTELServiceName != "nexorious" {
		t.Errorf("OTELServiceName = %q; want %q", cfg.OTELServiceName, "nexorious")
	}
	if !cfg.OTELMetricsEnabled {
		t.Errorf("OTELMetricsEnabled = false; want true (default on)")
	}
	if cfg.PprofEnabled {
		t.Errorf("PprofEnabled = true; want false (default off)")
	}
	if cfg.PprofAddr != "127.0.0.1:6060" {
		t.Errorf("PprofAddr = %q; want %q", cfg.PprofAddr, "127.0.0.1:6060")
	}
}

func TestLoad_ObservabilityOverrides(t *testing.T) {
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")
	t.Setenv("IGDB_CLIENT_ID", "testclientid")
	t.Setenv("IGDB_CLIENT_SECRET", "testclientsecret")
	t.Setenv("OTEL_SERVICE_NAME", "nexorious-staging")
	t.Setenv("OTEL_METRICS_ENABLED", "false")
	t.Setenv("PPROF_ENABLED", "true")
	t.Setenv("PPROF_ADDR", "127.0.0.1:7070")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.OTELServiceName != "nexorious-staging" {
		t.Errorf("OTELServiceName = %q; want %q", cfg.OTELServiceName, "nexorious-staging")
	}
	if cfg.OTELMetricsEnabled {
		t.Errorf("OTELMetricsEnabled = true; want false")
	}
	if !cfg.PprofEnabled {
		t.Errorf("PprofEnabled = false; want true")
	}
	if cfg.PprofAddr != "127.0.0.1:7070" {
		t.Errorf("PprofAddr = %q; want %q", cfg.PprofAddr, "127.0.0.1:7070")
	}
}

func TestLoad_TracingEndpointDefaultEmpty(t *testing.T) {
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")
	t.Setenv("IGDB_CLIENT_ID", "testclientid")
	t.Setenv("IGDB_CLIENT_SECRET", "testclientsecret")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "") // isolate from ambient OTel env

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.OTELExporterOTLPEndpoint != "" {
		t.Errorf("OTELExporterOTLPEndpoint = %q; want empty (tracing off by default)", cfg.OTELExporterOTLPEndpoint)
	}
}

func TestLoad_TracingEndpointOverride(t *testing.T) {
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")
	t.Setenv("IGDB_CLIENT_ID", "testclientid")
	t.Setenv("IGDB_CLIENT_SECRET", "testclientsecret")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.OTELExporterOTLPEndpoint != "http://localhost:4318" {
		t.Errorf("OTELExporterOTLPEndpoint = %q; want %q", cfg.OTELExporterOTLPEndpoint, "http://localhost:4318")
	}
}

func TestLoad_MetadataRefreshDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgresql://u:p@h/db")
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")
	t.Setenv("IGDB_CLIENT_ID", "testclientid")
	t.Setenv("IGDB_CLIENT_SECRET", "testclientsecret")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.MetadataRefreshWorkers != 1 {
		t.Errorf("MetadataRefreshWorkers = %d; want 1", cfg.MetadataRefreshWorkers)
	}
	if cfg.MetadataRefreshMinAge != "23h" {
		t.Errorf("MetadataRefreshMinAge = %q; want \"23h\"", cfg.MetadataRefreshMinAge)
	}
	if got := cfg.MetadataRefreshMinAgeDuration(); got != 23*time.Hour {
		t.Errorf("MetadataRefreshMinAgeDuration() = %v; want 23h", got)
	}
}

func TestMetadataRefreshMinAgeDuration_FallbackOnGarbage(t *testing.T) {
	// Every fallback trigger the helper guards against (parse error, zero, and
	// negative) must resolve to the 23h default.
	for _, in := range []string{"not-a-duration", "", "0s", "-1h"} {
		c := &config.Config{MetadataRefreshMinAge: in}
		if got := c.MetadataRefreshMinAgeDuration(); got != 23*time.Hour {
			t.Errorf("MetadataRefreshMinAgeDuration(%q) = %v; want 23h", in, got)
		}
	}
}

// A mistyped NOTIFY_BLOCKED_DESTINATIONS must stop the server, not leave it
// with a policy the admin did not ask for.
func TestLoad_NotifyBlockedDestinations(t *testing.T) {
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.NotifyBlockedDestinations != notify.BlockLocal {
		t.Errorf("default NotifyBlockedDestinations = %q; want %q", cfg.NotifyBlockedDestinations, notify.BlockLocal)
	}

	t.Setenv("NOTIFY_BLOCKED_DESTINATIONS", "private")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.NotifyBlockedDestinations != notify.BlockPrivate {
		t.Errorf("NotifyBlockedDestinations = %q; want %q", cfg.NotifyBlockedDestinations, notify.BlockPrivate)
	}

	t.Setenv("NOTIFY_BLOCKED_DESTINATIONS", "none")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.NotifyBlockedDestinations != notify.BlockNone {
		t.Errorf("NotifyBlockedDestinations = %q; want %q", cfg.NotifyBlockedDestinations, notify.BlockNone)
	}

	t.Setenv("NOTIFY_BLOCKED_DESTINATIONS", "off")
	if _, err := config.Load(); err == nil {
		t.Error("Load() accepted NOTIFY_BLOCKED_DESTINATIONS=off")
	}
}

func TestLoad_TrustedProxies(t *testing.T) {
	t.Setenv("DB_ENCRYPTION_KEY", "test-db-encryption-key-32-bytes!!")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Errorf("default TrustedProxies = %v, want none", cfg.TrustedProxies)
	}

	// Bare addresses are single hosts; ranges are CIDR; spaces are ignored.
	t.Setenv("TRUSTED_PROXIES", "10.0.0.1, 192.168.0.0/16,::1")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	var got []string
	for _, p := range cfg.TrustedProxies {
		got = append(got, p.String())
	}
	want := []string{"10.0.0.1/32", "192.168.0.0/16", "::1/128"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("TrustedProxies = %v, want %v", got, want)
	}

	for _, bad := range []string{"proxy.example", "10.0.0.0/33", "10.0.0.1:8080"} {
		t.Setenv("TRUSTED_PROXIES", bad)
		if _, err := config.Load(); err == nil {
			t.Errorf("TRUSTED_PROXIES=%q: Load() succeeded, want an error", bad)
		}
	}
}
