package api

import (
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/logging"
)

// forwardingHeaders are the headers a reverse proxy names the client in.
var forwardingHeaders = []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded"}

// clientAddressExtractor decides a request's client address, the one
// c.RealIP returns: the login attempt limit counts by it and a session records
// it. A request from a proxy in trusted (TRUSTED_PROXIES) has its client taken
// from X-Forwarded-For, walking back past trusted proxies only. Any other
// request's client is the connection's address, whatever it forwards; the
// first time one forwards an address, the server warns that its clients all
// share the proxy's address, naming the setting.
func clientAddressExtractor(trusted []config.ProxyRange) echo.IPExtractor {
	// Only the listed ranges: echo would otherwise also trust loopback,
	// link-local and private addresses.
	opts := []echo.TrustOption{echo.TrustLoopback(false), echo.TrustLinkLocal(false), echo.TrustPrivateNet(false)}
	for _, r := range trusted {
		n := r.IPNet
		opts = append(opts, echo.TrustIPRange(&n))
	}
	forwarded := echo.ExtractIPFromXFFHeader(opts...)
	direct := echo.ExtractIPDirect()

	isTrusted := func(addr string) bool {
		ip := net.ParseIP(addr)
		for _, r := range trusted {
			if ip != nil && r.Contains(ip) {
				return true
			}
		}
		return false
	}
	var warned atomic.Bool

	return func(req *http.Request) string {
		peer := direct(req)
		if isTrusted(peer) {
			return forwarded(req)
		}
		if !warned.Load() && forwardsAddress(req) && warned.CompareAndSwap(false, true) {
			slog.WarnContext(req.Context(),
				"a request names a forwarded client address, but its peer is not a trusted proxy; "+
					"the peer's address is used, so all clients behind it share one login attempt limit. "+
					"List the reverse proxy in TRUSTED_PROXIES",
				"peer_addr", peer, logging.Cat(logging.CategoryConfig))
		}
		return peer
	}
}

func forwardsAddress(req *http.Request) bool {
	for _, h := range forwardingHeaders {
		if req.Header.Get(h) != "" {
			return true
		}
	}
	return false
}
