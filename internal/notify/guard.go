package notify

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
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
	// 1918, IPv6 unique-local and carrier-grade NAT.
	BlockPrivate DestinationPolicy = "private"
	// BlockNone refuses nothing.
	BlockNone DestinationPolicy = "none"
)

// UnmarshalText reads a policy from its configured value, so an unknown value
// fails the config load instead of silently allowing everything.
func (p *DestinationPolicy) UnmarshalText(text []byte) error {
	switch v := DestinationPolicy(text); v {
	case BlockLocal, BlockPrivate, BlockNone:
		*p = v
		return nil
	default:
		return fmt.Errorf("unknown blocked-destinations value %q: want %q, %q or %q", text, BlockLocal, BlockPrivate, BlockNone)
	}
}

// ErrDestinationBlocked is the reason a send to a blocked address fails with.
// Its text reaches the user, who cannot change the policy, so it names who can.
var ErrDestinationBlocked = errors.New("this server does not send notifications to that address; an admin can allow it")

var (
	privateRanges = []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("fc00::/7"),
	}
	// nat64 is the well-known prefix that carries an IPv4 address in its last
	// four bytes: on a NAT64 network 64:ff9b::7f00:1 reaches 127.0.0.1.
	nat64 = netip.MustParsePrefix("64:ff9b::/96")
)

// blocks reports whether the policy refuses a connection to addr.
func (p DestinationPolicy) blocks(addr netip.Addr) bool {
	if p == BlockNone {
		return false
	}
	addr = addr.Unmap()
	if nat64.Contains(addr) {
		b := addr.As16()
		addr = netip.AddrFrom4([4]byte(b[12:]))
	}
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

// control is a [net.Dialer] Control function. It sees the address a connection
// is about to be made to, after name resolution, so a host name that resolves
// to a blocked address is refused like the address itself, and so is every
// address a redirect leads to.
func (p DestinationPolicy) control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("notify: dial address %q: %w", address, err)
	}
	if p.blocks(ap.Addr()) {
		return ErrDestinationBlocked
	}
	return nil
}

const (
	// requestTimeout bounds one HTTP request of a send, its body included.
	requestTimeout = 30 * time.Second
	// dialTimeout bounds one connection attempt.
	dialTimeout = 10 * time.Second
	// maxResponseBytes is how much of a response a service may read. Services
	// read whole responses into memory, and the server answering is the user's
	// choice, so an unbounded response is an unbounded allocation.
	maxResponseBytes = 1 << 20
	// maxRedirects is how many redirects one request follows.
	maxRedirects = 5
)

// senderOptions returns the options every shoutrrr sender is created with: the
// one HTTP client and the one dial function all of a send's connections go
// through, both held to the policy.
//
// The client is ours rather than shoutrrr's default so that the limits are the
// same for every service. A service uses it unchanged, which means a channel
// URL's skiptlsverify option has no effect: certificates are always verified.
//
// With an outbound proxy configured (HTTPS_PROXY), HTTP sends connect to the
// proxy, so the policy applies to the proxy's address and the proxy decides
// what is reachable.
func (p DestinationPolicy) senderOptions() types.SenderOptions {
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second, Control: p.control}

	transport := &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		DialContext:            dialer.DialContext,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           10,
		IdleConnTimeout:        30 * time.Second,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  requestTimeout,
		MaxResponseHeaderBytes: 64 << 10,
	}
	return types.SenderOptions{
		HTTPClient: &http.Client{
			Transport:     limitedBodies{transport},
			Timeout:       requestTimeout,
			CheckRedirect: checkRedirect,
		},
		DialContext: dialer.DialContext,
	}
}

// checkRedirect follows a redirect only on the host the request was first sent
// to. A redirect elsewhere would carry the channel's credentials, which
// services send in headers of their own, to a host the user did not name.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if req.URL.Host != via[0].URL.Host {
		return errors.New("refused a redirect to another host")
	}
	return nil
}

// limitedBodies is a RoundTripper whose response bodies end after
// maxResponseBytes.
type limitedBodies struct{ next http.RoundTripper }

func (l limitedBodies) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := l.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	res.Body = limitedBody{Reader: io.LimitReader(res.Body, maxResponseBytes), Closer: res.Body}
	return res, nil
}

type limitedBody struct {
	io.Reader
	io.Closer
}
