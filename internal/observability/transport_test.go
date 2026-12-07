package observability_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/observability"
)

// isPlainLoggingTransport reports whether rt is the bare logging round-tripper,
// i.e. not wrapped by otelhttp. otelhttp no longer exports its Transport type,
// so the check compares concrete types with logging.NewRoundTripper instead.
func isPlainLoggingTransport(rt http.RoundTripper) bool {
	return fmt.Sprintf("%T", rt) == fmt.Sprintf("%T", logging.NewRoundTripper(nil))
}

func TestHTTPTransport_AllDisabledIsPlain(t *testing.T) {
	prov, err := observability.Init(&config.Config{
		OTELServiceName:    "nexorious-test",
		OTELMetricsEnabled: false,
	}, "test")
	if err != nil {
		t.Fatalf("Init() error: %v", err)
	}
	t.Cleanup(func() { _ = prov.Shutdown(context.Background()) })

	if rt := observability.HTTPTransport(); !isPlainLoggingTransport(rt) {
		t.Errorf("HTTPTransport() = %T; want the plain logging round-tripper when metrics and tracing are both off", rt)
	}
}

func TestHTTPTransport_MetricsOnlyWrapsOtelhttp(t *testing.T) {
	prov, err := observability.Init(&config.Config{
		OTELServiceName:    "nexorious-test",
		OTELMetricsEnabled: true,
	}, "test")
	if err != nil {
		t.Fatalf("Init() error: %v", err)
	}
	t.Cleanup(func() { _ = prov.Shutdown(context.Background()) })

	if rt := observability.HTTPTransport(); isPlainLoggingTransport(rt) {
		t.Errorf("HTTPTransport() = %T; want otelhttp wrapping in metrics-only mode (client metrics feed #913)", rt)
	}
}

func TestHTTPTransport_TracingInjectsTraceparent(t *testing.T) {
	prov, err := observability.Init(&config.Config{
		OTELServiceName:    "nexorious-test",
		OTELMetricsEnabled: true,
		// Gate only: the exporter reads OTEL_EXPORTER_OTLP_ENDPOINT from the
		// env (unset here), so this literal value is never dialed.
		OTELExporterOTLPEndpoint: "http://127.0.0.1:4318",
	}, "test")
	if err != nil {
		t.Fatalf("Init() error: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		_ = prov.Shutdown(ctx) // no collector listening; flush error is fine
	})

	traceparentCh := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceparentCh <- r.Header.Get("traceparent")
	}))
	defer srv.Close()

	client := &http.Client{Transport: observability.HTTPTransport()}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	_ = resp.Body.Close()

	// parentbased_always_on (SDK default) samples the root client span, so the
	// W3C propagator must inject a traceparent header. This verifies the whole
	// chain: real provider → otelhttp transport → propagator.
	if got := <-traceparentCh; got == "" {
		t.Error("traceparent header not injected; otelhttp transport not wired to the real tracer provider")
	}
}
