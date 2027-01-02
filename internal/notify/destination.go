package notify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// DestinationPolicy names the addresses a notification send may not connect to
// (NOTIFY_BLOCKED_DESTINATIONS). A channel URL is typed by a user, so without a
// policy any user could make the server connect to whatever it can reach.
type DestinationPolicy string

const (
	// BlockLocal refuses loopback, link-local (which holds the cloud metadata
	// addresses) and unspecified addresses. It is the default.
	BlockLocal DestinationPolicy = "local"
	// BlockPrivate refuses what BlockLocal does, and the private ranges: RFC
	// 1918, carrier-grade NAT, the benchmarking range, IPv6 unique-local and
	// the deprecated IPv6 site-local range.
	BlockPrivate DestinationPolicy = "private"
	// BlockNone refuses nothing.
	BlockNone DestinationPolicy = "none"
)

// ParseDestinationPolicy reads a policy from its configured value
// (NOTIFY_BLOCKED_DESTINATIONS). An unknown value is an error naming the valid
// ones, so a typo stops the server instead of silently allowing everything.
func ParseDestinationPolicy(s string) (DestinationPolicy, error) {
	switch p := DestinationPolicy(s); p {
	case BlockLocal, BlockPrivate, BlockNone:
		return p, nil
	default:
		return "", fmt.Errorf("unknown blocked-destinations value %q: want %q, %q or %q", s, BlockLocal, BlockPrivate, BlockNone)
	}
}

// ErrDestinationBlocked is the reason a send to a blocked address fails with.
// Its text reaches the user, who cannot change the policy, so it names who can.
// A caller matches it with errors.Is on the error of [ShoutrrrSender.Send].
var ErrDestinationBlocked = errors.New("this server does not send notifications to that address; an admin can allow it")

var (
	privateRanges = []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
		netip.MustParsePrefix("198.18.0.0/15"), // benchmarking, used inside networks
		netip.MustParsePrefix("fc00::/7"),      // unique-local
		netip.MustParsePrefix("fec0::/10"),     // site-local, deprecated
	}
	// nat64 and nat64Local are the prefixes that carry an IPv4 address inside
	// an IPv6 one (RFC 6052, RFC 8215): on a NAT64 network 64:ff9b::7f00:1
	// reaches 127.0.0.1.
	nat64      = netip.MustParsePrefix("64:ff9b::/96")
	nat64Local = netip.MustParsePrefix("64:ff9b:1::/48")
)

// embeddedIPv4 returns the IPv4 address a NAT64 address stands for, or addr
// itself.
func embeddedIPv4(addr netip.Addr) netip.Addr {
	b := addr.As16()
	switch {
	case nat64.Contains(addr):
		return netip.AddrFrom4([4]byte(b[12:]))
	case nat64Local.Contains(addr):
		// A /48 prefix holds the address in bytes 6-7 and 9-10; byte 8 is unused.
		return netip.AddrFrom4([4]byte{b[6], b[7], b[9], b[10]})
	}
	return addr
}

// blocks reports whether the policy refuses a connection to addr.
func (p DestinationPolicy) blocks(addr netip.Addr) bool {
	if p == BlockNone {
		return false
	}
	addr = embeddedIPv4(addr.Unmap())
	if addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() || addr.IsUnspecified() {
		return true
	}
	if p != BlockPrivate {
		return false
	}
	for _, r := range privateRanges {
		if r.Contains(addr) {
			return true
		}
	}
	return false
}

// control returns a [net.Dialer] Control function. It sees the address a
// connection is about to be made to, after name resolution, so a host name that
// resolves to a blocked address is refused like the address itself, and so is
// every address a redirect leads to. Each refusal sets refused: services format
// the dial error into their own, so the error alone does not say a send was
// refused.
func (p DestinationPolicy) control(refused *atomic.Bool) func(_, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("notify: dial address %q: %w", address, err)
		}
		if p.blocks(ap.Addr()) {
			refused.Store(true)
			return ErrDestinationBlocked
		}
		return nil
	}
}

const (
	// sendTimeout bounds one send to one channel, whatever its service. It is
	// fixed: several services would otherwise take their limit from the
	// channel URL (SMTP's timeout option), which the user writes.
	sendTimeout = 30 * time.Second
	// dialTimeout bounds one connection attempt.
	dialTimeout = 10 * time.Second
	// tlsHandshakeTimeout bounds the TLS handshake of an HTTP connection.
	tlsHandshakeTimeout = 10 * time.Second
	// keepAlive is the interval of TCP keep-alive probes.
	keepAlive = 30 * time.Second
	// maxIdleConns and idleConnTimeout keep the HTTP connections a send
	// leaves open few and short-lived.
	maxIdleConns    = 10
	idleConnTimeout = 30 * time.Second
	// maxResponseBytes is how much of an HTTP response body a service may
	// read, and how much a send may read from a connection it dialed itself.
	// Services read whole responses and whole protocol lines into memory, and
	// the server answering is the user's choice, so an unbounded read is an
	// unbounded allocation.
	maxResponseBytes = 1 << 20
	// maxResponseHeaderBytes is how much of an HTTP response's headers is read.
	maxResponseHeaderBytes = 64 << 10
	// maxRedirects is how many redirects one request follows.
	maxRedirects = 5
)

// senderOptions returns the options a shoutrrr sender is created with, one set
// per send: the one HTTP client and the one dial function all of the send's
// connections go through, both held to the policy, and the time one send may
// take. A connection the policy refuses sets refused.
//
// The client is ours rather than shoutrrr's default so that the limits are the
// same for every service. A service uses it unchanged, which means a channel
// URL's skiptlsverify option has no effect on an HTTP service: its
// certificates are always verified. SMTP, XMPP and MQTT build their own TLS
// configuration on the dialled connection and still honour the option.
//
// The dial function serves the services that speak their own protocol over
// TCP (SMTP, XMPP, and MQTT, over WebSocket too). Its TCP connections end after
// maxResponseBytes read and when timeout has passed. XMPP also sends its DNS
// lookups through it. A UDP connection is returned as dialled, because Go's
// resolver frames DNS for UDP only on a [net.PacketConn]; the policy still
// applies to it, so a resolver on a blocked address is refused and XMPP dials
// the URL's host.
//
// With an outbound proxy configured (HTTPS_PROXY), HTTP sends connect to the
// proxy, so the policy applies to the proxy's address and the proxy decides
// what is reachable.
func (p DestinationPolicy) senderOptions(timeout time.Duration, refused *atomic.Bool) types.SenderOptions {
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: keepAlive, Control: p.control(refused)}

	transport := &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		DialContext:            dialer.DialContext,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           maxIdleConns,
		IdleConnTimeout:        idleConnTimeout,
		TLSHandshakeTimeout:    tlsHandshakeTimeout,
		ResponseHeaderTimeout:  timeout,
		MaxResponseHeaderBytes: maxResponseHeaderBytes,
	}
	return types.SenderOptions{
		HTTPClient: &http.Client{
			Transport:     limitedBodies{transport},
			Timeout:       timeout,
			CheckRedirect: checkRedirect,
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			if strings.HasPrefix(network, "udp") {
				return conn, nil
			}
			limited := &limitedConn{Conn: conn, remaining: maxResponseBytes, latest: time.Now().Add(timeout)}
			if err := limited.SetDeadline(time.Time{}); err != nil {
				conn.Close() //nolint:errcheck,gosec // the connection is being abandoned
				return nil, fmt.Errorf("notify: set connection deadline: %w", err)
			}
			return limited, nil
		},
		Timeout: timeout,
	}
}

// errResponseTooLarge ends a connection that sent more than maxResponseBytes.
var errResponseTooLarge = errors.New("the server sent more data than a notification service needs")

// limitedConn is a connection that fails its reads once maxResponseBytes have
// been read from it, and whose deadlines are never later than latest. A
// service sets a connection's deadline from its own timeout, which for SMTP
// comes from the channel URL.
type limitedConn struct {
	net.Conn
	remaining int64
	latest    time.Time
}

func (c *limitedConn) Read(p []byte) (int, error) {
	if c.remaining <= 0 {
		return 0, errResponseTooLarge
	}
	if int64(len(p)) > c.remaining {
		p = p[:c.remaining]
	}
	n, err := c.Conn.Read(p)
	c.remaining -= int64(n)
	return n, err
}

// clamp returns t, or latest when t is later or unset.
func (c *limitedConn) clamp(t time.Time) time.Time {
	if t.IsZero() || t.After(c.latest) {
		return c.latest
	}
	return t
}

func (c *limitedConn) SetDeadline(t time.Time) error      { return c.Conn.SetDeadline(c.clamp(t)) }
func (c *limitedConn) SetReadDeadline(t time.Time) error  { return c.Conn.SetReadDeadline(c.clamp(t)) }
func (c *limitedConn) SetWriteDeadline(t time.Time) error { return c.Conn.SetWriteDeadline(c.clamp(t)) }

// checkRedirect follows a redirect only on the host the request was first sent
// to, and never from HTTPS to HTTP. A redirect elsewhere would carry the
// channel's credentials, which services send in headers of their own, to a
// host the user did not name; one to HTTP would send them unencrypted.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if req.URL.Host != via[0].URL.Host {
		return errors.New("refused a redirect to another host")
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("refused a redirect from HTTPS to HTTP")
	}
	return nil
}

// limitedBodies is a RoundTripper whose response bodies end after
// maxResponseBytes: it wraps each in a cappedBody.
type limitedBodies struct{ next http.RoundTripper }

func (l limitedBodies) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := l.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	res.Body = cappedBody{Reader: io.LimitReader(res.Body, maxResponseBytes), Closer: res.Body}
	return res, nil
}

// CloseIdleConnections closes the idle connections of the wrapped transport, so
// that [http.Client.CloseIdleConnections] reaches it.
func (l limitedBodies) CloseIdleConnections() {
	if c, ok := l.next.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// cappedBody reads at most maxResponseBytes of a response body and closes the
// whole of it.
type cappedBody struct {
	io.Reader
	io.Closer
}
