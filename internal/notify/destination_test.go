package notify

import (
	"context"
	"errors"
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
		{"64:ff9b::7f00:1", true, true},      // NAT64 form of 127.0.0.1
		{"64:ff9b::a00:1", false, true},      // NAT64 form of 10.0.0.1
		{"64:ff9b::808:808", false, false},   // NAT64 form of 8.8.8.8
		{"64:ff9b:1:7f00:0:1::", true, true}, // local-use NAT64 form of 127.0.0.1
		{"64:ff9b:1:a00:0:1::", false, true}, // local-use NAT64 form of 10.0.0.1
		{"198.18.0.1", false, true},
		{"fec0::1", false, true},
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

func TestParseDestinationPolicy(t *testing.T) {
	for _, v := range []string{"local", "private", "none"} {
		if p, err := ParseDestinationPolicy(v); err != nil || string(p) != v {
			t.Errorf("ParseDestinationPolicy(%q) = %q, %v", v, p, err)
		}
	}
	// A typo must not fall back to a policy, least of all to allowing
	// everything, and the error must tell the admin what to write instead.
	for _, v := range []string{"", "Local", "all", "off", "bogus"} {
		p, err := ParseDestinationPolicy(v)
		if err == nil {
			t.Errorf("ParseDestinationPolicy(%q) = %q, want an error", v, p)
			continue
		}
		for _, want := range []string{`"local"`, `"private"`, `"none"`} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("ParseDestinationPolicy(%q) error %q does not name %s", v, err, want)
			}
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

// writeForever is a handler body that writes until the client stops reading.
func writeForever(w io.Writer, written *atomic.Int64) {
	chunk := []byte(strings.Repeat("A", 64<<10))
	for {
		n, err := w.Write(chunk)
		if written != nil {
			written.Add(int64(n))
		}
		if err != nil {
			return
		}
	}
}

// assertBlocked fails unless err says the destination is blocked and the
// server behind it received nothing.
func assertBlocked(t *testing.T, err error, hits *atomic.Int32) {
	t.Helper()
	if err == nil {
		t.Fatal("a send to a blocked address succeeded")
	}
	// shoutrrr flattens the dial error into its own text, so only the send
	// knowing its policy refused a dial makes the refusal recognisable.
	if !errors.Is(err, ErrDestinationBlocked) {
		t.Errorf("error is not recognisable as a refusal: %q", err)
	}
	if !strings.Contains(err.Error(), ErrDestinationBlocked.Error()) {
		t.Errorf("error does not say the destination is blocked: %q", err)
	}
	if hits.Load() != 0 {
		t.Errorf("the blocked server received %d requests", hits.Load())
	}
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
	assertBlocked(t, err, hits)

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
	assertBlocked(t, err, hits)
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
		writeForever(w, &written)
	})

	start := time.Now()
	// The send's outcome is the service's business; what matters is that it ends.
	_ = NewShoutrrrSender(BlockNone).Send(context.Background(), "generic+"+srv.URL+"/hook", "T", "B")
	if took := time.Since(start); took > sendTimeout {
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
	srv, _ := countingServer(t, func(w http.ResponseWriter, _ *http.Request) { writeForever(w, nil) })
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	res, err := BlockNone.senderOptions(sendTimeout, new(atomic.Bool)).HTTPClient.Do(req)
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

// tcpServer is a loopback TCP server that hands its first connection to serve.
func tcpServer(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		serve(conn)
	}()
	return l.Addr().String()
}

// SMTP dials through the sender's own dial function rather than the HTTP
// client, and formats the dial error into its own: the refusal must still be
// recognisable from Send's error.
func TestShoutrrrSenderRefusesBlockedSMTPAddress(t *testing.T) {
	var hits atomic.Int32
	addr := tcpServer(t, func(net.Conn) { hits.Add(1) })

	err := NewShoutrrrSender(BlockLocal).Send(context.Background(), "smtp://"+addr+"/?fromaddress=a@example.com&toaddresses=b@example.com", "T", "B")
	assertBlocked(t, err, &hits)
}

// A send that fails for any other reason is not a refusal.
func TestShoutrrrSenderOtherFailureIsNotARefusal(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}

	err = NewShoutrrrSender(BlockNone).Send(context.Background(), "generic://"+addr+"/hook?disabletls=yes", "T", "B")
	if err == nil {
		t.Fatal("a send to a closed port succeeded")
	}
	if errors.Is(err, ErrDestinationBlocked) {
		t.Errorf("a connection refused by the server reads as a policy refusal: %q", err)
	}
}

// SMTP and XMPP read from a connection they dial themselves, not through
// the HTTP client, and Go's SMTP reader takes a line of any length. A server
// that never ends its greeting must not be read without limit.
func TestShoutrrrSenderStopsReadingAnEndlessSMTPGreeting(t *testing.T) {
	var written atomic.Int64
	done := make(chan struct{})
	addr := tcpServer(t, func(conn net.Conn) {
		defer close(done)
		writeForever(conn, &written)
	})

	start := time.Now()
	err := NewShoutrrrSender(BlockNone).Send(context.Background(), "smtp://"+addr+"/?fromaddress=a@example.com&toaddresses=b@example.com", "T", "B")
	if err == nil {
		t.Fatal("a send to a server that never ends its greeting succeeded")
	}
	// The read cap ends the send; it must not wait for the timeout.
	if took := time.Since(start); took > sendTimeout/2 {
		t.Errorf("Send took %v", took)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the connection was still being read 10s after Send returned")
	}
	// Loose for the same reason as the HTTP test: socket buffers.
	if got := written.Load(); got > 64<<20 {
		t.Errorf("server wrote %d MiB before the sender stopped reading, want about %d MiB", got>>20, maxResponseBytes>>20)
	}
}

// SMTP takes its timeout from the channel URL. The user writes that URL, so
// it must not be able to extend a send.
func TestShoutrrrSenderIgnoresATimeoutInTheChannelURL(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	addr := tcpServer(t, func(net.Conn) { <-release }) // accepts, then says nothing

	const timeout = 300 * time.Millisecond
	sender := &ShoutrrrSender{policy: BlockNone, timeout: timeout}

	start := time.Now()
	err := sender.Send(context.Background(), "smtp://"+addr+"/?fromaddress=a@example.com&toaddresses=b@example.com&timeout=1h", "T", "B")
	if err == nil {
		t.Fatal("a send to a silent server succeeded")
	}
	if took := time.Since(start); took > 20*timeout {
		t.Errorf("Send took %v with a %v limit: the URL's timeout extended it", took, timeout)
	}
}

// A redirect from HTTPS to HTTP on the same host would repeat the request,
// credentials included, unencrypted.
func TestCheckRedirect(t *testing.T) {
	get := func(rawURL string) *http.Request {
		req, err := http.NewRequest(http.MethodGet, rawURL, nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		return req
	}
	tests := []struct {
		name    string
		from    string
		to      string
		refused bool
	}{
		{"same host", "https://hooks.example.com/a", "https://hooks.example.com/b", false},
		{"http to https on the same host", "http://hooks.example.com/a", "https://hooks.example.com/a", false},
		{"another host", "https://hooks.example.com/a", "https://other.example.com/a", true},
		{"another port", "https://hooks.example.com/a", "https://hooks.example.com:8443/a", true},
		{"https to http", "https://hooks.example.com:8443/a", "http://hooks.example.com:8443/a", true},
	}
	for _, tt := range tests {
		err := checkRedirect(get(tt.to), []*http.Request{get(tt.from)})
		if (err != nil) != tt.refused {
			t.Errorf("%s: checkRedirect = %v, want refused=%v", tt.name, err, tt.refused)
		}
	}
}

// networkFreeServices are the shoutrrr services that open no connection.
var networkFreeServices = map[string]bool{"logger": true}

// The policy and the limits reach a service only through the HTTP client or
// the dial function the sender injects. A service that accepts neither would
// connect on its own, past both, so a shoutrrr upgrade that adds one fails here.
// It cannot see a service that accepts one and also connects on its own: none
// does in v0.26.0, and an upgrade's new services are worth reading for it.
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

// Go's resolver frames DNS for UDP only on a net.PacketConn: XMPP's SRV lookups
// go through the guarded dial function, so a UDP connection must come back as
// dialled. The policy still applies to it.
func TestGuardedDialReturnsUDPAsDialled(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	t.Cleanup(func() { pc.Close() })
	addr := pc.LocalAddr().String()

	conn, err := BlockNone.senderOptions(sendTimeout, new(atomic.Bool)).DialContext(context.Background(), "udp", addr)
	if err != nil {
		t.Fatalf("udp dial to an allowed address: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, ok := conn.(net.PacketConn); !ok {
		t.Errorf("udp dial returned %T, not a net.PacketConn: DNS over it is framed as TCP", conn)
	}

	refused := new(atomic.Bool)
	_, err = BlockLocal.senderOptions(sendTimeout, refused).DialContext(context.Background(), "udp", addr)
	if !errors.Is(err, ErrDestinationBlocked) {
		t.Errorf("udp dial to a blocked address: err = %v, want ErrDestinationBlocked", err)
	}
	if !refused.Load() {
		t.Error("a refused udp dial did not mark the send refused")
	}
}

// TCP connections, DNS retries after a truncated UDP reply among them, keep the
// read cap and the deadline clamp.
func TestGuardedDialCapsTCP(t *testing.T) {
	addr := tcpServer(t, func(net.Conn) {})
	conn, err := BlockNone.senderOptions(sendTimeout, new(atomic.Bool)).DialContext(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("tcp dial: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, ok := conn.(*limitedConn); !ok {
		t.Errorf("tcp dial returned %T, want the capped connection", conn)
	}
}
