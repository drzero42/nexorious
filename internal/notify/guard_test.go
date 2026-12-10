package notify

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

func TestDestinationPolicyBlocks(t *testing.T) {
	tests := []struct {
		addr    string
		local   bool
		private bool
	}{
		{"127.0.0.1", true, true},
		{"127.8.9.10", true, true},
		{"::1", true, true},
		{"::ffff:127.0.0.1", true, true},
		{"0.0.0.0", true, true},
		{"::", true, true},
		{"169.254.169.254", true, true}, // cloud metadata
		{"fe80::1", true, true},
		{"64:ff9b::7f00:1", true, true},    // NAT64 form of 127.0.0.1
		{"64:ff9b::a00:1", false, true},    // NAT64 form of 10.0.0.1
		{"64:ff9b::808:808", false, false}, // NAT64 form of 8.8.8.8
		{"10.0.0.1", false, true},
		{"172.16.5.4", false, true},
		{"172.32.0.1", false, false},
		{"192.168.1.1", false, true},
		{"::ffff:192.168.1.1", false, true},
		{"100.64.0.1", false, true},
		{"fd00::1", false, true},
		{"8.8.8.8", false, false},
		{"2606:4700:4700::1111", false, false},
	}
	for _, tt := range tests {
		addr := netip.MustParseAddr(tt.addr)
		if got := BlockLocal.blocks(addr); got != tt.local {
			t.Errorf("BlockLocal.blocks(%s) = %v, want %v", tt.addr, got, tt.local)
		}
		if got := BlockPrivate.blocks(addr); got != tt.private {
			t.Errorf("BlockPrivate.blocks(%s) = %v, want %v", tt.addr, got, tt.private)
		}
		if BlockNone.blocks(addr) {
			t.Errorf("BlockNone.blocks(%s) = true", tt.addr)
		}
	}
}

func TestDestinationPolicyUnmarshalText(t *testing.T) {
	for _, v := range []string{"local", "private", "none"} {
		var p DestinationPolicy
		if err := p.UnmarshalText([]byte(v)); err != nil || string(p) != v {
			t.Errorf("UnmarshalText(%q) = %q, %v", v, p, err)
		}
	}
	// A typo must not fall back to a policy, least of all to allowing everything.
	for _, v := range []string{"", "Local", "all", "off"} {
		var p DestinationPolicy
		if err := p.UnmarshalText([]byte(v)); err == nil {
			t.Errorf("UnmarshalText(%q) = %q, want an error", v, p)
		}
	}
}

// countingServer is a loopback HTTP server that counts its requests.
func countingServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if handler != nil {
			handler(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// port returns the port of a test server's URL.
func port(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	_, p, err := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatalf("split %q: %v", srv.URL, err)
	}
	return p
}

func TestShoutrrrSenderRefusesBlockedAddress(t *testing.T) {
	srv, hits := countingServer(t, nil)

	err := NewShoutrrrSender(BlockLocal).Send(context.Background(), "generic+"+srv.URL+"/hook", "T", "B")
	if err == nil {
		t.Fatal("a send to a loopback address succeeded under the local policy")
	}
	if !strings.Contains(err.Error(), ErrDestinationBlocked.Error()) {
		t.Errorf("error does not say the destination is blocked: %q", err)
	}
	if hits.Load() != 0 {
		t.Errorf("the blocked server received %d requests", hits.Load())
	}

	if err := NewShoutrrrSender(BlockNone).Send(context.Background(), "generic+"+srv.URL+"/hook", "T", "B"); err != nil {
		t.Fatalf("send under the none policy: %v", err)
	}
	if hits.Load() != 1 {
		t.Errorf("server received %d requests under the none policy, want 1", hits.Load())
	}
}

// The policy is checked on the address a name resolves to, not on the URL: a
// host name that points at a blocked address is no way around it.
func TestShoutrrrSenderRefusesNameResolvingToBlockedAddress(t *testing.T) {
	srv, hits := countingServer(t, nil)

	err := NewShoutrrrSender(BlockLocal).Send(context.Background(), "generic+http://localhost:"+port(t, srv)+"/hook", "T", "B")
	if err == nil {
		t.Fatal("a send to a name resolving to loopback succeeded under the local policy")
	}
	if !strings.Contains(err.Error(), ErrDestinationBlocked.Error()) {
		t.Errorf("error does not say the destination is blocked: %q", err)
	}
	if hits.Load() != 0 {
		t.Errorf("the blocked server received %d requests", hits.Load())
	}
}

// A redirect to another host would hand the channel's request, and any
// credentials in its headers, to a host the user never named.
func TestShoutrrrSenderRefusesRedirectToAnotherHost(t *testing.T) {
	target, targetHits := countingServer(t, nil)
	// Same server address, another host name: enough to be another host.
	elsewhere := "http://localhost:" + port(t, target) + "/"
	entry, entryHits := countingServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere, http.StatusTemporaryRedirect)
	})

	err := NewShoutrrrSender(BlockNone).Send(context.Background(), "generic+"+entry.URL+"/hook", "T", "B")
	if err == nil {
		t.Fatal("a send redirected to another host succeeded")
	}
	if entryHits.Load() != 1 {
		t.Errorf("entry server received %d requests, want 1", entryHits.Load())
	}
	if targetHits.Load() != 0 {
		t.Errorf("the redirect target received %d requests", targetHits.Load())
	}
}

// GHSA-9xpq-qmjr-w4xw: a server answering with an endless body made the sender
// read it all into memory, long after Send had returned.
func TestShoutrrrSenderStopsReadingAnEndlessResponse(t *testing.T) {
	var written atomic.Int64
	done := make(chan struct{})
	srv, _ := countingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		defer close(done)
		chunk := []byte(strings.Repeat("A", 64<<10))
		for {
			n, err := w.Write(chunk)
			written.Add(int64(n))
			if err != nil {
				return
			}
		}
	})

	start := time.Now()
	// The send's outcome is the service's business; what matters is that it ends.
	_ = NewShoutrrrSender(BlockNone).Send(context.Background(), "generic+"+srv.URL+"/hook", "T", "B")
	if took := time.Since(start); took > requestTimeout {
		t.Errorf("Send took %v, longer than one request may", took)
	}

	// Once Send has returned nothing reads the response any more, so the
	// server's writes fail and its handler ends.
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the response was still being read 10s after Send returned")
	}
	// The server can write more than the sender reads, by what the two socket
	// buffers hold, so the bound is loose. Before the fix this was gigabytes.
	if got := written.Load(); got > 64<<20 {
		t.Errorf("server wrote %d MiB before the sender stopped reading, want about %d MiB", got>>20, maxResponseBytes>>20)
	}
}

// The generic webhook bounds its own read; other services may not. The injected
// client bounds the body for all of them.
func TestSenderClientCapsEveryResponseBody(t *testing.T) {
	srv, _ := countingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		chunk := []byte(strings.Repeat("A", 64<<10))
		for {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	res, err := BlockNone.senderOptions().HTTPClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if len(body) != maxResponseBytes {
		t.Errorf("read %d bytes of an endless body, want %d", len(body), maxResponseBytes)
	}
}

func TestShoutrrrSenderEndsWithItsContext(t *testing.T) {
	release := make(chan struct{})
	srv, _ := countingServer(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := NewShoutrrrSender(BlockNone).Send(ctx, "generic+"+srv.URL+"/hook", "T", "B")
	if err == nil {
		t.Fatal("a send to a server that never answers succeeded")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("Send returned %v after its context ended", took)
	}
}

// networkFreeServices are the shoutrrr services that open no connection.
var networkFreeServices = map[string]bool{"logger": true}

// The policy and the limits reach a service only through the HTTP client or
// the dial function the sender injects. A service that accepts neither would
// connect on its own, past both, so a shoutrrr upgrade that adds one fails here.
func TestEveryShoutrrrServiceTakesTheGuardedConnection(t *testing.T) {
	r := &router.ServiceRouter{}
	schemes := r.ListServices()
	if len(schemes) == 0 {
		t.Fatal("shoutrrr lists no services")
	}
	for _, scheme := range schemes {
		if networkFreeServices[scheme] {
			continue
		}
		service, err := r.NewService(scheme)
		if err != nil {
			t.Errorf("%s: %v", scheme, err)
			continue
		}
		_, takesClient := service.(types.HTTPClientSetter)
		_, takesDial := service.(types.DialContextSetter)
		if !takesClient && !takesDial {
			t.Errorf("service %q accepts neither an HTTP client nor a dial function: its connections bypass the destination policy", scheme)
		}
	}
}
