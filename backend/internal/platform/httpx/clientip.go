package httpx

import (
	"net"
	"net/http"
)

// ClientIP extracts the peer address from RemoteAddr.
//
// No ProxyHeaders/RealIP middleware is mounted, so RemoteAddr is the real peer:
// trusting X-Forwarded-For here would let a client forge the address recorded in
// the refresh-token audit column.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		// Unparseable address: record nothing rather than a misleading value.
		return ""
	}
	return host
}
