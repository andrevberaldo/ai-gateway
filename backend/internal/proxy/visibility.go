package proxy

import (
	"net"
	"net/http"
	"net/netip"

	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
)

// EdgeHeader is set by the panel's nginx, the gateway's only public entry, on
// every request it forwards. It overwrites any value the client sends.
const EdgeHeader = "X-Gateway-Edge"

// errPrivate answers exactly like a missing service, so a caller on the
// internet cannot tell a private service exists. Its code only feeds the
// gateway_proxy_denied_total metric.
var errPrivate = httpx.NewError(http.StatusNotFound, "not_found", "not found")

// FromInternet reports whether a request came from the internet. Only calls
// from the private network (Railway's, or docker compose's) reach private
// services. A request counts as internal only when all of these hold:
//
//   - it did not come through the panel's edge (no X-Gateway-Edge);
//   - it did not come through any other proxy (no X-Forwarded-For), which
//     covers a public domain added to the gateway itself later;
//   - it was sent from a private or loopback address.
//
// Anything else is treated as the internet, so a doubtful case fails closed.
func FromInternet(r *http.Request) bool {
	if r.Header.Get(EdgeHeader) != "" || r.Header.Get("X-Forwarded-For") != "" ||
		r.Header.Get("Forwarded") != "" || r.Header.Get("X-Real-Ip") != "" {
		return true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return true
	}
	ip = ip.Unmap()
	return !(ip.IsLoopback() || ip.IsPrivate())
}
